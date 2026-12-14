# What's new in cub kubara

`cub kubara` brings the add-ons Kubara manages for your clusters into
ConfigHub, without changing how Kubara works. Each Kubara component gets a base, each cluster
gets a variant, and after handover Kubara's hub delivers only what each
stage approved. The [guide](user/cub-kubara.md) is the full walkthrough.

## 0.7.0, 2026-12-14

**Kubara v0.19.0 support and k8sbot v0.2.18.**

What changed:

- **Declarative `PlatformSetup` (`kubara.io/v1alpha7`).** `platform.Load` now
  reads Kubara v0.19.0's CRD configuration (`spec.bootstrapCatalog`,
  `spec.gitops`, `spec.hub`, `spec.spokes[]`) alongside legacy `v1alpha4`–`v1alpha6`
  `clusters[]` configs. `plan.Build` accepts `v1alpha4`–`v1alpha7`, checks
  `spec.gitops.engine` (`argocd`), and uses `gitops.selfManaged` on
  `PlatformSetup` hubs.
- **Kubara `2026.50.2` CalVer catalogs embedded and made the default.**
  `bootstrap-v2026.50.2` (3 services, adding `cluster-credential-rotator` on the
  hub) and `general-v2026.50.2` (17 services) are now snapshotted in
  `internal/catalog/data/` and included in `tools/snapshot`.
- **Hub `cluster-credential-rotator` rendered automatically.** `RenderCluster`
  now renders `cluster-credential-rotator` on the hub whenever the hub's
  `argo-cd` values include it in `bootstrapValues.applicationSets`, keeping
  `plan`, `render`, `apply`, `handover` and `check` aligned on Kubara v0.19.0.
- **`cub kubara init` targets Kubara v0.19.0 by default.** With the default
  `2026.50.2` catalog, `init` writes `PlatformSetup` (`kubara.io/v1alpha7`) with
  `clusterSecrets.provider: auto-rotator`, `networking.ingress.className: traefik`,
  and canonical `GITOPS_*` + `ARGOCD_PASSWORD` keys in `.env.example`, and omits
  the removed `--env-file` flag from its `Next` commands. Passing
  `--catalog-version 1.1.0`, `3.0.0`, or `5.1.0` keeps the legacy `v1alpha4`
  output for Kubara v0.15–v0.18.
- **k8sbot v0.2.18.** `handover.sh` now installs `ghcr.io/confighub/k8sbot:v0.2.18`
  (up from `v0.2.14`), keeping `OBSERVE_CONFIG_FILE` and `CONFIGHUB_TARGET` unset
  so hourly-rotated spoke cluster Secrets are never observed back into ConfigHub.
- **Kind lab updated for Kubara v0.19.0.** `up.sh`, `upgrade.sh`, and
  `rebootstrap.sh` detect Kubara v0.19+ to drop `--env-file` and onboard the
  spoke through `cluster-credential-rotator`, while keeping the v0.15–v0.18 path.
- **Workshop Helm Catalog snapshot refreshed to `791f91ea5`.** Embedded evidence
  now covers 192 catalog versions, marking `cert-manager 1.21.3`,
  `external-secrets 2.15.0`, and `metrics-server 3.14.0` as `checked` in the
  `2026.50.2` catalogs.

Checked live on the kind lab against hub.confighub.com (ConfigHub v0.11.41,
`cub` v0.11.41) with Kubara v0.19.0 (`PlatformSetup` `kubara.io/v1alpha7`,
`2026.50.2` catalogs) and `CONFIGHUB_AGENT` set: `up.sh` (zero-secret
generation, `cluster-credential-rotator` spoke onboarding), `run.sh` in full
(`apply.sh`, `handover.sh` with `k8sbot` v0.2.18 routing all 6 ApplicationSets
including `cluster-credential-rotator`, `Healthy` gate, `Degraded` block and
`demote` recovery), and `handback.sh` (0 of 296 objects pruned, all 13
non-ConfigHub Secrets unchanged, new Git commit synced). See the
[run of 2026-12-14](../examples/kind-lab/run-v019-2026-12-14.log).

## 0.6.0, 2026-12-08

**Upgrade now if you use hub.confighub.com, or any ConfigHub from v0.10 on.**
On those, the `handover.sh` that 0.5 writes stops at step 2 with
`unknown command "set-target" for "cub unit"`: ConfigHub v0.10 took the Target
off Units. 0.6.0 also lets an agent run the scripts, and installs k8sbot,
argobot's new name. 0.6.0's `handover.sh` needs ConfigHub v0.10 or newer,
where a Unit takes its Space's release Target; on ConfigHub v0.9, stay on
0.5.2.

```bash
cub plugin upgrade kubara-confighub
cub kubara apply <kubara-dir> --out <dir>
cub kubara handover <kubara-dir> --out <dir>
```

Use the same `--prefix`, `--stages` and `--gateway` as before. Then run
`apply.sh` and `handover.sh` from `<dir>` as before. On a hub you handed over
with 0.5 or earlier, run `handover.sh` again: it moves the hub from argobot to
k8sbot.

What changed:

- **Each variant Space names its release Target.** `handover.sh` sets
  `--release-target` on each variant Space, and each Unit takes it. It no
  longer runs `cub unit set-target`, which cub v0.10 removed.
- **The empty first release does not count.** From ConfigHub v0.11.26 a
  Space gets an empty release, of no Units, when it gets a release Target.
  `handover.sh` counts a variant as released only when a release holds its
  Unit, and before it changes the hub it stops if any variant has only the
  empty one: Argo CD reading it would delete what Git deployed.
  `cub kubara check` fails a cluster whose newest release holds nothing,
  where it passed it before as synced and healthy. A development build of
  0.6.0 without this fix took cert-manager, traefik and metrics-server off
  the kind lab's spoke; the released 0.5 never got that far on v0.10 or later.
- **Agents can run the scripts.** From ConfigHub v0.11.31, with
  `CONFIGHUB_AGENT` set, `cub` refuses a write that does not say why it is
  made. `apply.sh` left it off `cub variant create`, and off the
  `cub changeorder create` it prints at the end. Every write in `apply.sh`,
  `handover.sh` and `handback.sh` now gives `--change-desc` or
  `--description`, and so does every command they print. So does the kind
  lab's `run.sh`. A test checks each script, and the guides, against the
  commands `cub` v0.11.33 requires it for.
- **k8sbot replaces argobot.** argobot is now called k8sbot, and gets no new
  releases. `handover.sh` installs `ghcr.io/confighub/k8sbot:v0.2.14`, the
  release `cub cluster` installs. It reads the same environment variables.
  The names change: the namespace `k8sbot`, the Secret `k8sbot-secrets`, the
  Role `k8sbot-argocd`, the Channel `<prefix>-targets/k8sbot`, and the service
  account `<prefix>-k8sbot`. Live status now says `Reporter: k8sbot`.
- **Moving a hub from argobot.** Run `handover.sh` again. It removes the
  `argobot` namespace and Role from the hub, installs k8sbot, and waits until
  k8sbot has reported each variant Space. Then it deletes argobot's Channel
  `<prefix>-targets/argobot` and its service account `<prefix>-argobot`, with
  its keys. `handback.sh` removes either bot, and either account's keys.
- **The kind lab's `down.sh` deletes the lab's Components too**, and the
  `<prefix>-k8sbot` service account. Spaces are deleted with
  `--recursive-force`, because a release puts a delete gate on each Unit it
  deploys (ConfigHub v0.11.27).
- The ConfigHub SDK it is built with moves to v0.11.33, which needs Go 1.26.

Checked live on the kind lab against hub.confighub.com (ConfigHub v0.11.33),
with `CONFIGHUB_AGENT` set: `apply.sh`, `handover.sh` and all of `run.sh`, a
hub moved from argobot v0.2.3 to k8sbot, and `handback.sh`. See the
[run of 2026-12-08](../examples/kind-lab/run-v011-2026-12-08.log).

## 0.5.2, 2026-10-26

**Credentials are no longer copied into an annotation.** `handover.sh` wrote
Argo CD's gateway Secret, which holds a token, and argobot's Secret, which
holds a private key, with `kubectl apply`. `apply` keeps a copy of what it
applies, credentials and all, in the Secret's
`kubectl.kubernetes.io/last-applied-configuration` annotation, which shows up
where a Secret's data is usually hidden. Both Secrets are now written with
`create`, or `replace` when they exist, and `replace` removes a copy an
earlier version left. Run `handover.sh` again to clean a hub handed over with
an earlier version. The kind lab's `up.sh` writes the spoke's cluster Secret
the same way.

Checked on a kind cluster: a Secret written with `apply` held the copy; after
`handover.sh`'s write it held only its own `confighub.com/token-jti`
annotation, and a re-run left it so.

## 0.5.1, 2026-10-26

**A second approver's stage waits again for the first release.** On ConfigHub
v0.9.2 and later, a change order a variant took nothing from reads Released
although nothing was published. 0.5.0 published such a variant as it stands in
every stage, so with `--approve-stages dev`, prod's first release went out
without the second person and `handover.sh` did not stop for them. Now
`handover.sh` publishes it only in a stage it may approve. In any other stage
it prints `cub release publish <space>` for someone else to run, and exits 2
before it changes the hub, as it does for an approval.

**Hand over to a ConfigHub on your own machine.**
- `--gateway http://<host>:<port>` names a gateway that serves plain HTTP;
  `handover.sh` then tells Argo CD not to use TLS for it, and `check` and
  `handback` take the same form.
- `--confighub-url` gives argobot the address the hub cluster reaches
  ConfigHub at, when that is not the server of your `cub` context, such as
  `127.0.0.1`, which no pod can reach.
- The kind lab takes `GATEWAY` and `CONFIGHUB_URL` for the same.

The local-hub path has been run with tests and offline checks; it has not been
run again against a local ConfigHub since it was rebased onto 0.5.0.

## 0.5.0, 2026-10-26

**Service accounts replace the server worker.** ConfigHub is retiring
workers. `handover.sh` used to create `<prefix>-targets/server-worker`, which
Argo CD pulled the gateway with and argobot ran as. It now creates two
service accounts with no role in the organization:
- `<prefix>-delivery`, with View and ViewChildren on each Target. Argo CD
  pulls the gateway with a token of it, username `token`.
- `<prefix>-argobot`, with the same and EditChildren, which recording live
  status takes. argobot signs in with a key of it.

Two accounts, so that the token in Argo CD's repository Secret can pull
releases but cannot write live status.

- **argobot v0.2.3.** It signs in with the key, and hears of each published
  release on the Channel `<prefix>-targets/argobot`, which `handover.sh`
  creates and lets `<prefix>-argobot` claim.
- **Credentials are kept while they still work.** Run again, `handover.sh`
  keeps the token in the repository Secret while ConfigHub still lists it,
  and keeps argobot's key while ConfigHub still has it registered. Otherwise
  it issues a new one, and revokes the tokens or removes the keys it issued
  earlier for this hub. So a re-run does not pile up live tokens, and a hub
  onboarded again after its service accounts were deleted gets a working key.
- **Who may run it.** Issuing a token or a key takes Impersonate on the
  service account, which whoever created it has; organization admins need no
  grant. When `handover.sh` has to issue one and cannot, it stops and names
  the command that gives Impersonate.
- **`handback.sh`** also revokes the tokens and removes the keys
  `handover.sh` issued for the hub. The service accounts stay.
- **Needs `cub` and ConfigHub v0.9.0 or newer,** and `jq` and `openssl` where
  `handover.sh` runs. `handover.sh` checks `cub`, `jq` and `openssl` before it
  changes anything; it does not check the ConfigHub server's version.
- **The first release on ConfigHub v0.9.2 or newer.** A change order a variant
  took nothing from reads Released there although nothing was published, so
  `handover.sh` skipped publishing and Argo CD found no release. It now counts
  a variant as released only once it has a published release, and publishes
  a variant as it stands when its change order passed over every unit as
  already taken, as `cub argo` and `cub flux` do since confighub/examples#308.

**What was run.** On the kind lab, with Kubara v0.15.0, `cub` v0.9.0 and
ConfigHub v0.9.5, `run.sh` passed in full
([log](../examples/kind-lab/run-service-accounts-2026-10-26.log)). Also run:
deleting both service accounts and running `handover.sh` again, which issued a
new token and key and left argobot reporting, and `handback.sh`, which revoked
the token and removed the key.

To move a hub handed over with 0.4.0 or earlier, write `handover.sh` with
this version and run it again. Then nothing uses the worker, and you can
remove it:

```bash
cub worker delete --space <prefix>-targets server-worker
```

## 0.4.0, 2026-10-09

**Live status is recorded on the Release, where ConfigHub now reads it.**
ConfigHub v0.8.2 moved live status from the Space annotation
`confighub.com/live-status` onto each Release. Its `Healthy` gate and its UI
read only the Release since then. `handover.sh` from 0.3.0 installs argobot
v0.1.8, which writes the annotation, so against ConfigHub v0.8.2 or newer a
stage that requires `Healthy` never opens.

- **argobot v0.1.9.** `handover.sh` installs it. It records each
  Application's sync and health on the release the Application synced.
- **The grant.** Recording takes `EditChildren` on the Target a release was
  published to. `handover.sh` gives the worker's bot user that on each
  cluster's Target, including Targets an earlier run made. It no longer gives
  it `Edit` on each variant Space. A Space handed over with 0.3.0 keeps that
  grant; remove it with
  `cub space update <space> --permission "-Edit:<bot user>"`. The bot user is
  `cub worker get --space <prefix>-targets server-worker -o jq=.BridgeWorker.UserID`.
  The new grant is wider than the live status: it covers the labels and
  annotations of the releases published to that Target, and withdrawing one.
- **Step 6 waits on the Release.** It waits until the newest published release
  of each variant Space has a status from this start of argobot, and prints
  the release, its sync and its health.
- **The gate no longer passes on the release before.** The gate reads the
  newest published release. Until Argo CD has synced it, it holds no live
  status and the gate refuses. The guide's warning about that gap is gone.
- **argobot pulls each release at once.** argobot v0.1.9 finds an Application
  by the Space its source reads, so it now asks Argo CD to pull Kubara's
  Applications when a release is published
  (confighub/argobot#13). On the kind lab each release was pulled within
  seconds.
- **`handover.sh` checks `cub`.** It stops before changing anything when `cub`
  is older than v0.8.2, which does not show a release's live status.

To move a hub handed over with 0.3.0: write `handover.sh` again with this
version and run it. It is safe to run again, and changes only the grant,
argobot's image and the wait.

**What was run.** On the kind lab, with Kubara v0.15.0, `cub` v0.8.7 and
ConfigHub v0.8.11, all of `run.sh` passed, from scratch
([log](../examples/kind-lab/run-live-status-2026-10-09.log)): `handover.sh`
with argobot v0.1.9 and only the Target grant, a promotion refused with "has
no live status for release 3 yet" and accepted once dev was Healthy on that
release, and a broken release refused with "release 4 is not healthy
(Degraded)".

Needs `cub` and ConfigHub v0.8.2 or newer. Part of confighub/helm-expt#2113.

## 0.3.0, 2026-10-02

`cub kubara` now works with ConfigHub v0.8.0 and `cub` v0.8.0, and `check`
asks ConfigHub through the SDK. Use `cub` and ConfigHub v0.8.0 or newer with
this release.

**`check` no longer runs `cub`.** `check` and `check --record` used to run
`cub release list` and `cub attestation create`, and read what they printed.
They now ask ConfigHub in the plugin's own process, through the ConfigHub SDK
(`core/cubapi` v0.8.0). This is the Kubara step of confighub/helm-expt#2063.
- What `check` prints, its verdicts, how it judges health, "not yet", and the
  attestation it records are the same as before: the same type, revision,
  claims and note.
- The login is the one `cub` passes a plugin, which is what you get when you
  run `cub kubara check`. `CUB_CONTEXT` still chooses another context. Run
  on its own, the plugin uses `CUB_SERVER` and `CUB_TOKEN`, or else `cub`'s
  current context.
- With no login, `check` says so and how to get one, instead of passing on an
  error from `cub`.
- `check` still runs `kubectl`, to read Kubara's hub.

**The scripts still use `cub`, on purpose.** `apply.sh`, `handover.sh` and
`handback.sh` are for you to read and then run, so every step in them is a
`cub` or `kubectl` command you can run yourself. helm-expt#2063 leaves open
whether that changes.

**Fixed for ConfigHub v0.8.0.** Three things `handover.sh` did stopped working:
- **Targets.** A Target no longer names a worker, a provider or parameters,
  and `cub target create` takes only its name. `handover.sh` now creates the
  server worker with `cub worker create --is-server-worker --org-role none`,
  and gives the worker's bot user View and ViewChildren on each cluster's
  Target, which is how Argo CD may pull the releases published for it. It no
  longer writes `worker.json`.
- **argobot.** argobot v0.1.7 found its Targets by the worker they named, and
  stopped at start-up with ``unrecognized attribute name `BridgeWorkerID` ``,
  so `handover.sh` failed at step 6 with "no live status yet". `handover.sh`
  now installs argobot v0.1.8, which finds its Targets by that grant.
- **Live status.** A worker used to be allowed to write to the Spaces that
  released to its Targets. Now it needs a grant, and argobot's writes were
  refused with `permission denied`. `handover.sh` gives the worker's bot user
  Edit on each variant Space, and on no other Space. Edit covers the Space's
  own fields, such as its annotations and labels; ConfigHub v0.8.0 has no
  narrower grant for the live status alone.

`check` also works around a fault in SDK core v0.8.0: its `ResolveClient`
reads `CUB_CONFIG`, which names `cub`'s config directory, as the config file.

Every other `cub` command the scripts run was checked against `cub` v0.8.0
and needed no change.

**What was run.** On the kind lab, with Kubara v0.16.0, `cub` v0.8.0 and
ConfigHub v0.8.0, all of `run.sh` passed, from scratch
([log](../examples/kind-lab/run-sdk-2026-10-02.log)): `apply.sh`,
`handover.sh`, `check`, argobot's live status, a change released to dev and
then prod, `check --record`, a promotion gated on dev's health, and a broken
release held back from prod and demoted. The log ends with `check` run on its
own with only `CUB_CONTEXT`, with only `CUB_SERVER` and `CUB_TOKEN`, and with
no login.

## 0.2.5, 2026-10-01

Every chart version Kubara's 3.0 catalogs pin is now checked in the
ConfigHub Workshop Catalog. The Workshop added the 14 that were missing,
published and signed (confighub/helm-expt#2052). `cub kubara services` and
`cub kubara plan` now show each 3.0 service as `checked`, with a link to its
chart page, where before most said which nearby versions the Workshop had.

The snapshot reads the Workshop Catalog at helm-expt `3e63edb`. The 5.x
catalogs gain the same versions wherever they pin them.

## 0.2.4, 2026-09-30

A cold read of the guide found six things to fix before handing the plugin
to someone outside ConfigHub. Each is fixed or tested here.

**A second person can approve handover's releases.** `handover.sh` used to
approve every first release, prod included, as the person who ran it.
`cub kubara handover --approve-stages dev` now names the stages it may
approve. `none` approves no stage. The default is still every stage.
- In another stage, it promotes each release and stops before publishing it.
  It prints one `cub variant approve` command per release, and exits 2
  before it changes the hub.
- It stops the same way where a workflow does not count its approval, as
  after `apply --allow-authors=false`.
- Run it again once someone else has approved. It resumes the same change
  orders, so it publishes what they approved. It skips what has released,
  and does not promote or approve a stage again.
- A re-run used to treat a change order as done once its last stage was
  promoted, even when prod's publish had failed. It now waits until every
  variant has released it.
- On the kind lab, handover stopped before prod. Each release got a second
  approval, and the second run handed the hub over
  ([log](../examples/kind-lab/run-approve-2026-09-30.log)).

**`kubara bootstrap` after handover, tested.** On a hub that has been handed
over, `kubara bootstrap` hands it back to Git without a word:
- It writes Kubara's Git sources back into every routed ApplicationSet.
- Every Application then syncs from Git. On the kind lab, metrics-server went
  from ConfigHub's three replicas to Git's one.
- `cub kubara check` names it: `it still lists Git sources`.
- Running `handover.sh` again is the whole recovery. On the kind lab,
  nothing was pruned, and metrics-server went back to three replicas
  ([log](../examples/kind-lab/rebootstrap-2026-09-30.log)).
- The guide now says to run `handover.sh` straight after any
  `kubara bootstrap`.

**`--stages` must name every stage.** A stage that `--stages` left out used
to go last, after prod, with no warning. `plan`, `apply`, `handover`, `check`
and `handback` now refuse it, and name the stage. They also refuse a stage
no cluster has, and a stage named twice. The default order is unchanged.

**Helm's error comes through.** When helm failed, `render` and `apply`
printed only `Use --debug flag to render out invalid YAML`. They now print
helm's own error, then the chart and each values file they passed.

**The work directory stays clean.**
- Rendering used to let helm write `charts/*.tgz` and `Chart.lock` into the
  platform's Git repository. Renders now read a copy of the charts.
- What helm fetched is cached in your user cache directory, under
  `cub-kubara/chart-dependencies`, until a chart changes.
- `cub kubara init` writes a `.gitignore` that keeps out `.env`, which holds
  the Argo CD password and a Git token, and the fetched charts. An existing
  `.gitignore` keeps every line, and gains only the lines it lacks.

**`init` refuses a second `--hub`.** It used to keep the last one and exit 0.

## 0.2.3, 2026-09-30

**Check judges health.** `cub kubara check --record` used to record a Pass
while Argo CD reported an Application Degraded. On the kind lab it did so for
cert-manager. Health is now part of the verdict.
- Degraded or Missing is a failure that names the Application, and `--record`
  writes a rejection.
- Progressing, or any other health that is not Healthy yet, is "not yet".
  `check` records nothing and exits non-zero, so run it again later.
- Each attestation carries the Application's health as a claim.
- `--record` stays off by default.

**Render.** `cub kubara render <kubara-dir> --out <dir>` renders each service
for each cluster the way Kubara's ApplicationSets deliver it. It writes each
service's objects and a manifest, `render.json`: each cluster's enabled
services, and each service's chart and version, values files, API versions,
object count and digest. It also names the one owner of each object two
services render. It uses the same renderer as `apply`, and contacts no
cluster and no ConfigHub server. `cub stack from-kubara` in the ConfigHub
Workshop is moving to it, so there is one way to render as Kubara delivers.
- Each rendered document now ends in one newline. Helm 4.3 leaves blank lines
  between documents that helm 4.1 does not, and a render no longer changes
  with them. This applies to `apply` renders too.

**Kubara's 5.x catalogs.** Tests now hold general 5.1.0 and bootstrap 5.0.1
to the same wiring as 3.0.0, in `services`, `init` and `plan`.

**Live status after handover.** `handover.sh` now installs argobot on the hub.
argobot writes each Argo CD Application's sync and health to its variant Space,
as `confighub.com/live-status`, so a stage can require `Healthy`. It runs as the
Targets' server worker, not as a person, and may read and patch only Argo CD
Applications. On the kind lab, prod refused a release that left dev Degraded.
- The status names the release Argo CD synced. Neither argobot nor the gate
  compares it with the latest release, so the gate can pass on the previous
  release's health for a few minutes. Run `check` on the stage ahead first.

**Hand the hub back to Git.** `cub kubara handback` writes `handback.sh`, which
points Kubara's ApplicationSets and AppProject back at Git, and removes argobot
and the gateway credential. It stops first if Argo CD would prune anything.
Secrets keep their live values. ConfigHub keeps every Space and release, so
`handover.sh` hands the hub over again.

**A new Kubara catalog, as a reviewed change.** Run `apply` and `apply.sh`
again after `kubara generate`. Each base whose render changed takes the
difference as one three-way merge that keeps changes made in ConfigHub, in a
change order for you to take through the stages.
- `apply.sh` used to create each base with `--allow-exists`, which with cub
  v0.6.8 merges a new render into an existing base with no change order. It now
  creates a base only once.

**Kubara v0.16.** The kind lab runs on Kubara v0.16.0 with no change to
`cub kubara`. There, catalogs bootstrap 5.0.1 and general 5.1.0 took traefik
v3.7.13 to dev, then prod. An Argo CD upgrade does not land on kind, because
the hub's argocd Application waits for an Ingress address that never comes.

**The kind lab.** `KIND` names its clusters, so a lab can run beside another,
and `EMAIL` sets cert-manager's ACME contact. `upgrade.sh` takes newer catalogs
through the stages, and `handback.sh` hands the hub back to Git. The recorded
runs are `run-2026-09-30.log`, `handback-2026-09-30.log` and
`run-v0.16-2026-09-30.log`.

## 0.2.2, 2026-09-28

**Handover stops a sync Argo CD started from Git.** On the kind lab, the
hub's argocd Application had a sync from Git still running at handover. On
kind that sync waits forever for an Ingress address. After the switch, Argo CD
retried it against the ConfigHub source and could never finish. `handover.sh`
now stops such a sync, as `argocd app terminate-op` does, and the automated
sync starts again from ConfigHub. It no longer carries on quietly after a
timeout.
- `cub kubara check` names a sync from Git that is still running, and says to
  run `handover.sh` again.
- The [kind lab](../examples/kind-lab/README.md) builds a Kubara hub and spoke
  on your laptop and runs the whole story.

## 0.2.1, 2026-09-28

**Running handover.sh again is safe mid-rollout.** A component whose variants
all have a release is skipped, because a change made since then belongs to
your own change orders. argo-cd is still checked, because handover changes its
base.

## 0.2.0, 2026-09-28

**Handover.** `cub kubara handover` writes `handover.sh`. It gives each
cluster a Target and releases every variant an ApplicationSet delivers, stage by stage. It then points
each of Kubara's ApplicationSets at the cluster's approved release in
ConfigHub, after checking that Argo CD would delete nothing. The first live
run found three faults, and each is fixed in this release. The
[log](../examples/cub-kubara/lab-handover-2026-09-28.log) shows them.
- Server-side apply kept the Git `sources` that Kubara's bootstrap owns, so
  the hub stayed on Git. The script now removes them.
- Kubara's AppProject lists no `sourceRepos`, because its Git repository is
  scoped to the project, so Argo CD refused the gateway. The script now gives
  the AppProject the gateway first.
- Each release's change order is named after the base's revision, so a
  routing change is released when the script runs again.

**Check.** `cub kubara check` says, for each variant, whether the cluster runs
the release its stage approved. With `--record` it writes each result into
ConfigHub as an attestation.

**Rendering the way Kubara delivers.** `apply` renders each service with the
release name, namespace and values order of Kubara's ApplicationSets, and
bootstrap-crds as CRDs only. `--capabilities <cluster>=<context>` renders with
each cluster's own Kubernetes version and APIs. Before this, a preview found
that Argo CD would have deleted 48 objects from the hub's own Argo CD.

## 0.1.0, 2026-09-28

The first release: `services`, `init`, `plan` and `apply`.
- `services` lists Kubara's catalog with the ConfigHub Workshop's evidence
  for each chart version.
- `init` writes a Kubara `config.yaml`.
- `plan` shows, offline, what ConfigHub would hold: a base per component, a
  variant per cluster, and stages from Kubara's `stage` field.
- `apply` writes `apply.sh`, which creates it all in ConfigHub. Secrets go in
  with their keys and without their values.
