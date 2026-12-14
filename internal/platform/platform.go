// Package platform reads a Kubara platform: its config.yaml, and, when Kubara
// has generated it, the exact chart versions it wrote.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/confighub/kubara-confighub/internal/catalog"
)

// Config is the part of Kubara's config.yaml that cub kubara reads:
// legacy v1alpha4-v1alpha6 configs (top-level clusters[]) and Kubara v0.19.0+
// PlatformSetup resources (kubara.io/v1alpha7 with spec.gitops, spec.hub and
// spec.spokes). Both normalize into Clusters with Type set to "hub" or "spoke".
type Config struct {
	APIVersion       string    `yaml:"apiVersion"`
	Kind             string    `yaml:"kind"`
	Version          string    `yaml:"version"`
	BootstrapCatalog string    `yaml:"bootstrapCatalog"`
	GitOps           *GitOps   `yaml:"gitops"`
	Clusters         []Cluster `yaml:"clusters"`
}

// GitOps is the top-level gitops section of Kubara v0.19.0+ PlatformSetup configs.
type GitOps struct {
	Engine         string `yaml:"engine"`
	SelfManaged    string `yaml:"selfManaged"`
	ClusterSecrets struct {
		Provider string `yaml:"provider"`
	} `yaml:"clusterSecrets"`
}

// IsPlatformSetup reports whether the config uses Kubara's declarative
// PlatformSetup CRD format (v0.19.0+, kubara.io/v1alpha7).
func (c Config) IsPlatformSetup() bool {
	return c.Kind == "PlatformSetup" || strings.HasPrefix(c.APIVersion, "kubara.io/")
}

type Cluster struct {
	Name    string `yaml:"name"`
	Stage   string `yaml:"stage"`
	Type    string `yaml:"type"`
	DNSName string `yaml:"dnsName"`
	ArgoCD  struct {
		SelfManaged string `yaml:"selfManaged"`
	} `yaml:"argocd"`
	Catalogs []string                 `yaml:"catalogs"`
	Services map[string]ServiceConfig `yaml:"services"`
}

type ServiceConfig struct {
	Status string `yaml:"status"`
}

type rawConfig struct {
	APIVersion       string    `yaml:"apiVersion"`
	Kind             string    `yaml:"kind"`
	Version          string    `yaml:"version"`
	BootstrapCatalog string    `yaml:"bootstrapCatalog"`
	GitOps           *GitOps   `yaml:"gitops"`
	Hub              *Cluster  `yaml:"hub"`
	Spokes           []Cluster `yaml:"spokes"`
	Clusters         []Cluster `yaml:"clusters"`
	Spec             *rawSpec  `yaml:"spec"`
}

type rawSpec struct {
	BootstrapCatalog string    `yaml:"bootstrapCatalog"`
	GitOps           *GitOps   `yaml:"gitops"`
	Hub              *Cluster  `yaml:"hub"`
	Spokes           []Cluster `yaml:"spokes"`
	Clusters         []Cluster `yaml:"clusters"`
}

func (r rawConfig) normalize() Config {
	c := Config{
		APIVersion:       r.APIVersion,
		Kind:             r.Kind,
		Version:          r.Version,
		BootstrapCatalog: r.BootstrapCatalog,
		GitOps:           r.GitOps,
	}
	hub, spokes, clusters := r.Hub, r.Spokes, r.Clusters
	if r.Spec != nil {
		if c.Version == "" && r.APIVersion != "" {
			if _, v, ok := strings.Cut(r.APIVersion, "/"); ok {
				c.Version = v
			} else {
				c.Version = r.APIVersion
			}
		}
		if r.Spec.BootstrapCatalog != "" {
			c.BootstrapCatalog = r.Spec.BootstrapCatalog
		}
		if r.Spec.GitOps != nil {
			c.GitOps = r.Spec.GitOps
		}
		hub, spokes, clusters = r.Spec.Hub, r.Spec.Spokes, r.Spec.Clusters
	}
	if hub != nil && hub.Name != "" {
		h := *hub
		h.Type = "hub"
		if c.GitOps != nil && h.ArgoCD.SelfManaged == "" {
			if c.GitOps.SelfManaged != "" {
				h.ArgoCD.SelfManaged = c.GitOps.SelfManaged
			} else {
				h.ArgoCD.SelfManaged = "enabled"
			}
		}
		c.Clusters = append(c.Clusters, h)
	}
	for _, s := range spokes {
		s.Type = "spoke"
		if s.ArgoCD.SelfManaged == "" {
			s.ArgoCD.SelfManaged = "disabled"
		}
		c.Clusters = append(c.Clusters, s)
	}
	c.Clusters = append(c.Clusters, clusters...)
	return c
}

// Enabled lists the services a cluster turns on, sorted.
func (c Cluster) Enabled() []string {
	var out []string
	for name, svc := range c.Services {
		if svc.Status == "enabled" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Platform is a config plus what Kubara generated from it, when present.
type Platform struct {
	Dir    string
	Config Config
	// Generated maps a chart directory under platform-components/helm to the
	// upstream charts its Chart.yaml pins, when Kubara has generated the platform.
	Generated map[string][]catalog.Chart
}

// Load reads a Kubara work directory or a config.yaml.
func Load(path string) (Platform, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Platform{}, err
	}
	p := Platform{Dir: path}
	configPath := path
	if info.IsDir() {
		configPath = filepath.Join(path, "config.yaml")
	} else {
		p.Dir = filepath.Dir(path)
	}
	b, err := os.ReadFile(configPath)
	if err != nil {
		return p, fmt.Errorf("no Kubara config: %w", err)
	}
	var raw rawConfig
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return p, fmt.Errorf("%s: %w", configPath, err)
	}
	p.Config = raw.normalize()
	if len(p.Config.Clusters) == 0 {
		return p, fmt.Errorf("%s names no clusters; is it a Kubara config.yaml?", configPath)
	}
	p.Generated = readGenerated(filepath.Join(p.Dir, "platform-components", "helm"))
	return p, nil
}

func readGenerated(dir string) map[string][]catalog.Chart {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := map[string][]catalog.Chart{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "template-library" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "Chart.yaml"))
		if err != nil {
			continue
		}
		var chart struct {
			Dependencies []struct {
				Name       string `yaml:"name"`
				Version    string `yaml:"version"`
				Repository string `yaml:"repository"`
			} `yaml:"dependencies"`
		}
		if yaml.Unmarshal(b, &chart) != nil {
			continue
		}
		var deps []catalog.Chart
		for _, d := range chart.Dependencies {
			if d.Name == "template-library" || strings.HasPrefix(d.Repository, "file://") {
				continue
			}
			deps = append(deps, catalog.Chart{Name: d.Name, Version: strings.TrimPrefix(d.Version, "v"), RawVersion: d.Version, Repository: d.Repository})
		}
		out[e.Name()] = deps
	}
	return out
}

// CatalogVersion is the general catalog version the config reads, and whether
// every cluster agrees on it.
func (c Config) CatalogVersion() (string, []string) {
	var problems []string
	seen := map[string]bool{}
	for _, cl := range c.Clusters {
		var general []string
		for _, ref := range cl.Catalogs {
			name, version, ok := catalog.ParseRef(ref)
			if !ok {
				problems = append(problems, fmt.Sprintf("cluster %s reads a catalog cub kubara does not recognise: %s", cl.Name, ref))
				continue
			}
			if name == "general" {
				general = append(general, version)
				seen[version] = true
			}
		}
		switch len(general) {
		case 0:
			problems = append(problems, fmt.Sprintf("cluster %s reads no Kubara general catalog, so its services cannot be resolved", cl.Name))
		case 1:
		default:
			problems = append(problems, fmt.Sprintf("cluster %s reads %d general catalogs (%s); cub kubara expects one", cl.Name, len(general), strings.Join(general, ", ")))
		}
	}
	var versions []string
	for v := range seen {
		versions = append(versions, v)
	}
	sort.Strings(versions)
	switch len(versions) {
	case 0:
		return "", append(problems, "no cluster reads Kubara's general catalog")
	case 1:
		return versions[0], problems
	default:
		return versions[len(versions)-1], append(problems, fmt.Sprintf("clusters read different general catalog versions (%s); plan uses %s", strings.Join(versions, ", "), versions[len(versions)-1]))
	}
}
