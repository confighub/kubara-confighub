package handover

import "fmt"

// K8sbotImage is the k8sbot release handover installs on the hub, the newest,
// as cub cluster installs since cub v0.11.11. k8sbot watches Argo CD's
// Applications and records each one's sync and health on the release it
// synced, in its variant Space, where ConfigHub's Healthy gate and its UI read
// live status. It signs in as a service account with a key, and hears of
// published releases on a Channel. See https://github.com/confighub/k8sbot.
//
// k8sbot was called argobot. cub kubara 0.5 and earlier installed argobot;
// handover.sh removes it from the hub before it installs k8sbot, and handback.sh
// removes either.
const K8sbotImage = "ghcr.io/confighub/k8sbot:v0.2.14"

// MinimumCub is the first cub, and the ConfigHub release it goes with, that
// has service accounts.
const MinimumCub = "v0.9.0"

// pullAccount is the service account Argo CD pulls the gateway with, and
// botAccount the one k8sbot runs as.
func pullAccount(prefix string) string { return prefix + "-delivery" }
func botAccount(prefix string) string  { return prefix + "-k8sbot" }

const (
	k8sbotNamespace = "k8sbot"
	k8sbotSecret    = "k8sbot-secrets"
	// k8sbotChannel is the Channel's slug in the Targets' Space, the name cub
	// cluster gives a cluster's Channel too.
	k8sbotChannel = "k8sbot"
	// k8sbotRole is the Role in Argo CD's namespace, named as k8sbot's own
	// manifest names it.
	k8sbotRole = "k8sbot-argocd"
)

// What cub kubara 0.5 and earlier installed, under k8sbot's old name. handover
// and handback read these names to remove it; neither installs it.
func oldBotAccount(prefix string) string { return prefix + "-argobot" }

const (
	argobotNamespace = "argobot"
	argobotChannel   = "argobot"
	argobotRole      = "argobot"
)

// k8sbotManifest is k8sbot's own deployment for Argo CD (manifests/k8sbot.yaml
// in its repository), pinned to K8sbotImage, with narrower access to the
// cluster. k8sbot reads and patches Argo CD Applications in the Argo CD
// namespace, and nothing else: Kubara's Argo CD namespace holds repository
// credentials, so the Role names only Applications. It leaves out
// CONFIGHUB_TARGET, and the k8sbot-read ClusterRole that serves it: the hub
// serves several Targets, and the facts would describe the hub alone. The
// Secret it reads is not in the manifest; handover.sh writes it with a key of
// the k8sbot service account.
func k8sbotManifest(targets string) string {
	return fmt.Sprintf(`# k8sbot, as cub kubara handover installs it on Kubara's hub.
# It records each Argo CD Application's sync and health on the release the
# Application synced, in the ConfigHub Space its OCI source names.
# It runs as a service account the Targets grant EditChildren, with a key
# handover.sh writes to the %[3]s Secret, and hears of each published release
# on the Channel %[5]s/%[6]s.
apiVersion: v1
kind: Namespace
metadata:
  name: %[1]s
  labels:
    pod-security.kubernetes.io/enforce: restricted
    pod-security.kubernetes.io/audit: restricted
    pod-security.kubernetes.io/warn: restricted
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: k8sbot
  namespace: %[1]s
---
# k8sbot watches Applications, and patches an Application's refresh
# annotation when ConfigHub publishes a release. It needs nothing else, and
# nothing outside the Argo CD namespace.
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: %[7]s
  namespace: %[2]s
rules:
  - apiGroups: ["argoproj.io"]
    resources: ["applications"]
    verbs: ["get", "list", "watch", "patch"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: %[7]s
  namespace: %[2]s
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: %[7]s
subjects:
  - kind: ServiceAccount
    name: k8sbot
    namespace: %[1]s
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: k8sbot
  namespace: %[1]s
  labels:
    app: k8sbot
spec:
  replicas: 1
  selector:
    matchLabels:
      app: k8sbot
  template:
    metadata:
      labels:
        app: k8sbot
    spec:
      serviceAccountName: k8sbot
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        runAsGroup: 3000
        fsGroup: 2000
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: k8sbot
          image: %[4]s
          env:
            - name: CONFIGHUB_URL
              valueFrom:
                secretKeyRef:
                  name: %[3]s
                  key: CONFIGHUB_URL
            - name: CONFIGHUB_AUTH_PRIVATE_KEY
              valueFrom:
                secretKeyRef:
                  name: %[3]s
                  key: CONFIGHUB_AUTH_PRIVATE_KEY
            - name: CONFIGHUB_CHANNEL
              value: %[5]s/%[6]s
            - name: GITOPS_CONTROLLER
              value: argocd
            - name: ARGO_NAMESPACE
              value: %[2]s
            - name: ARGO_REFRESH_TYPE
              value: hard
          ports:
            - name: metrics
              containerPort: 9090
          resources:
            requests:
              cpu: 25m
              memory: 64Mi
            limits:
              memory: 128Mi
          securityContext:
            allowPrivilegeEscalation: false
            privileged: false
            readOnlyRootFilesystem: true
            runAsNonRoot: true
            capabilities:
              drop: ["ALL"]
`, k8sbotNamespace, argoNamespace, k8sbotSecret, K8sbotImage, targets, k8sbotChannel, k8sbotRole)
}
