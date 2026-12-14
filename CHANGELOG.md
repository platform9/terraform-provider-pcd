# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- `pcd_cluster`: creating a cluster no longer fails on PCD 2026.12 with
  `400 gpu.mode must be "passthrough" or "vgpu"` when the configuration has no `gpu` block or leaves `mode` unset,
  and neither does updating a cluster whose state holds an empty `gpu.mode`, which is what earlier provider
  versions saved for it. The provider sent `"mode": ""` for a mode the configuration does not set; earlier PCD
  releases stored that, and 2026.12 refuses it. An unset or empty `mode` is now left out of the request: PCD then
  gives a new cluster its own default mode, where the release has one, and keeps the stored mode on an update.
  Clusters already in state plan no change. `gpu = { enabled = false, mode = "passthrough" }`, the way around the
  error with earlier versions, keeps working and is no longer needed. With `enabled = true`, set `mode`: PCD
  releases before 2026.8 refuse an enabled cluster without one, and on PCD 2026.12 the next update of an enabled
  cluster that has no stored mode sets `passthrough`, or fails when one of its hosts does not report support
  for it.

## [0.1.23] - 2026-11-14

### Added

- The **`pcd_compute_instance_change_tenant` action** (Terraform 1.14 or later) moves an instance, with its ports
  and attached volumes, to another project: the PCD UI's Change Tenant. Nova checks everything before it moves
  anything; when a check fails (a floating IP, a server group, a security group the target project does not own,
  a volume with snapshots, and others) the action fails with Nova's message. After Nova answers, the action reads
  the instance until it reports the new project; it moves nothing and warns when the instance is already there.
  Needs an admin token.
- **`pcd_cluster_vmha_config`**: a cluster's VM high-availability settings, the evacuation speed (`conservative`,
  `balanced` or `aggressive`; how long PCD waits before it restarts a failed host's VMs elsewhere) and the NFS
  heartbeat path, which PCD's `hamgr` service keeps and the PCD UI's cluster dialogs set in releases whose UI has
  them. A setting left out of the configuration keeps the cluster's value; `nfs_heartbeat_path = ""` turns the
  storage heartbeat off. hamgr's other tuning settings, its integer `cooldown` among them, are not attributes of
  this resource, and setting the evacuation speed resets two of them, `cooldown` and `host_config.post_delay`, to
  that speed's fixed values. PCD cannot delete these settings, so destroying the resource leaves them in place,
  also for a later cluster of the same name, and warns. A write for a cluster created moments ago waits, up to six
  minutes, until hamgr learns of a cluster the resource manager already has. Import with the cluster name works for
  a cluster whose configuration hamgr already holds; for one with none, declare the resource and apply, and the
  first write creates it.

### Documentation

- The importing guide's new section "Moving an instance to another project" hands a moved instance from one
  configuration to another with `removed` and `import`, and lists the checks Nova makes before a move.
- `pcd_cluster`: the `vm_high_availability` description now also says that the evacuation speed and NFS heartbeat
  path are set with `pcd_cluster_vmha_config`.

## [0.1.22] - 2026-11-13

### Added

- **`pcd_compute_lease_policy`**, a project's VM lease policy in mors, PCD's VM lease service, as the PCD UI's
  Manage Lease Policy sets it: how long a VM in the project may live, in minutes from its creation, and whether
  mors then powers it off (`power off`, the default) or deletes it (`delete`). mors checks leases about once a
  minute, so creating a policy, or shortening one, acts within a minute on the project's VMs that are already
  older than the new duration, except VMs that have their own lease, and a VM powered off because its lease ran
  out is powered off again on every pass. Changing `action` from `power off` to `delete` deletes those VMs
  within a minute, including the ones mors had already powered off. Destroying the policy also removes every
  per-VM lease in the project, and so does replacing it (for example with `-replace`, or by renaming the
  resource without a `moved` block): the VMs fall back to the policy until the next apply writes their leases
  again. Leases set outside this configuration, with the PCD UI's Customize Lease for example, are not written
  again. mors itself accepts any duration and any action, so the provider checks both at plan time. A policy
  applies in the provider's region. Import with the project ID.
- **`pcd_compute_instance_lease`**, one VM's own lease in mors, in place of its project's policy, as the PCD
  UI's Customize Lease sets it. `expiry` is a UTC time written like `2026-12-31T23:59:59Z`, the only form mors
  accepts, and may be at most one policy period from the apply: mors takes a later one when the lease is
  created but then refuses every update that leaves the expiry beyond one policy period. Before creating the
  lease, the provider checks with Nova that the VM belongs to the project, which mors does not, and refuses a
  project without a lease policy, where mors would never act on the lease. The policy therefore exists before
  the lease does, so a VM already older than the policy has no lease for a moment and mors may act on it first:
  to protect such a VM, apply the policy with a duration longer than the VM's age, add the lease, and shorten
  the policy in a later apply. Destroying the lease returns the VM to the project's policy, counted from the
  VM's creation, so a VM older than the policy is then powered off or deleted within about a minute. Import
  with `<project_id>/<instance_id>`.
- **`pcd_identity_federation_mapping`**, a Keystone federation mapping: the rules that turn the attributes a
  SAML identity provider asserts into a user name, an email address and a group. `rules` is the rule list as
  JSON, sent exactly as written so every part of Keystone's mapping language survives, and compared by content,
  so a hand-formatted value does not show a change on every plan. The resource owns the whole rule list:
  editing SAML groups in the PCD UI rewrites the same mapping, and the next apply reverts it. Keystone's
  `schema_version` for the mapping is left at Keystone's default. Import with the mapping name.
- **`pcd_identity_federation_identity_provider`**, a Keystone identity provider: its domain, its remote IDs
  (the SAML entity IDs it is trusted for), `enabled` (default `true`; Keystone's own default is `false`) and a
  description. Destroying or replacing it also removes its protocols and
  the link to every user who signed in through it; those users must be deleted before they can sign in through a
  new identity provider in the same domain. Import with the identity provider name.
- **`pcd_identity_federation_protocol`**, the protocol that ties an identity provider to a mapping. PCD single
  sign-on uses `saml2`. Import with `<identity_provider>/<name>`.
- **`pcd_identity_sso_configuration`**, PCD's SAML single sign-on configuration, as the PCD UI's SAML Config
  saves it: the identity provider's entity ID, its metadata URL and the Shibboleth attribute map. Creating,
  changing or destroying the configuration restarts Keystone's web server and the Shibboleth daemon for about
  half a minute, sometimes longer, which the PCD UI also waits out. The resource waits after every write until Keystone and the
  SSO service answer again, so the resources that depend on it run after the restart. Destroying it does not
  delete users who signed in through it. It refuses to overwrite a configuration that already exists, which
  can be imported instead, and reports PCD's assertion consumer service URL and entity ID for the identity
  provider's side. The SSO service is not in the service catalog: the provider finds it on the host of the
  identity endpoint, and `endpoint_overrides` takes a `hagrid` entry for when that host is not reachable.
  Import with the identity provider name, `IDP1` for the default domain.

### Documentation

- A [single sign-on guide](docs/guides/sso.md) and a runnable example under `examples/complete/sso/`: the SSO
  configuration, the identity provider, a group with a role on a project, the mapping that puts users who sign
  in into it, and the `saml2` protocol, with the names that must match and how the Keystone restart is handled.

## [0.1.21] - 2026-11-13

### Added

- **`pcd_identity_domain` resource and data source**, so Keystone domains — the containers the PCD UI lists
  under Domains — can be created, renamed, described, enabled and disabled in place, and destroyed. Keystone
  refuses to delete an enabled domain, so destroy disables the domain and then deletes it; if the delete itself
  is refused, the error says the domain was left disabled. Destroying a domain deletes everything in it:
  Keystone removes every project, user and group in the domain and every identity provider registered to it, and
  the servers, volumes and networks of those projects are left without an owner. The provider refuses, at plan
  time, to disable or destroy Keystone's `default` domain, because it holds the PCD administrator, and the domain
  that the user or project it authenticates as belongs to or that its token is scoped to, because the change
  would cut off the provider's own access. The data source looks a domain up by ID or exact name;
  `pcd_identity_project` cannot find domains, because Keystone leaves them out of the project list.
- **`pcd_identity_inherit_role_assignment`**, an inherited role grant (Keystone's OS-INHERIT `inherited_to_projects`):
  the role applies to every current and future project in a domain, or to every project below a project, but not
  to the domain or project itself. This is the grant the PCD UI's "Domain-Level Access" makes for users and for SSO
  groups. It takes the same attributes and five-part import ID as `pcd_identity_role_assignment`, and is the port
  of terraform-provider-openstack's `openstack_identity_inherit_role_assignment_v3`.
- **`email` and `display_name` on `pcd_identity_user`**, and as computed attributes of the matching data source,
  stored as the Keystone extra attributes `email` and `displayname` that the PCD UI reads: the Users list shows the
  display name, and VM owner search shows the email, falling back to the user ID when there is none, as for every
  user Terraform has created so far. The PCD UI's own "Email" field is the user's `name`; the UI expects the two to
  match and copies `name` into `email` whenever someone edits the user there, so set `email` to the same address
  as `name` to avoid drift. Leaving either attribute unset leaves the server's value alone, so existing
  configurations plan no change; set `""` to clear one.
- **`pcd_identity_user_mfa`**, multi-factor authentication for a user, as the PCD UI's self-service "Multifactor
  Authentication" setting does it, but for any user an administrator manages: it enrolls a TOTP secret as a Keystone
  credential and sets the user's `multi_factor_auth_rules` so every login needs the password and a passcode. The
  secret is generated when not given and kept in state, marked sensitive. A refresh reports rules changed outside
  Terraform through `enforced`, and the next apply restores them. Destroy deletes the credential and, when the user
  has no other TOTP credential, removes the user's MFA rules, so the user can log in by any enabled method
  again; the PCD UI's own "disable" instead leaves a password-only rule, which also locks the user out of application
  credentials and single sign-on. While another TOTP credential remains (the new one during a create-before-destroy
  replacement, or a secret the user enrolled themselves), destroy keeps the rules and warns that the MFA rules were
  left in place. While MFA is on, Keystone checks the rules for every login, so the user cannot use application
  credentials or single sign-on. The provider refuses to turn MFA on for the user it authenticates as. To manage MFA
  a user set up in the PCD UI, import it instead of creating it. If the TOTP credential is deleted outside
  Terraform, the next apply enrolls a new secret unless `totp_secret` is set, and the user must add it to their
  authenticator app.
- **`user_id` on `pcd_compute_quotaset`**, for the per-user compute quotas the PCD UI sets from the Users page: with
  it, the resource manages one user's quotas within `project_id`. The ID and import ID gain the user as a third part,
  `<project_id>/<region>/<user_id>`; project quota sets keep their two-part IDs, and existing configurations plan no
  change. Destroying a user quota set removes the user's overrides, so the user falls back to the project's quotas;
  Nova removes all of that user's overrides in the project, including fields the resource does not set. Destroying a
  project quota set still leaves its quotas as they are. A user's quotas must fit within what the project has left,
  and a project's quotas cannot go below the sum of its users', so raise the project first (`depends_on`) and lower
  the users first. In a user quota set, the fields you do not set show the project's values, or the user's
  existing override, and appear as "(known after apply)" whenever the user quota set changes.

### Changed

- `pcd_identity_role_assignment` now looks only for a direct grant when it refreshes or imports, as
  terraform-provider-openstack does. It used to search all role assignments, which also matched an inherited grant
  on the same domain or project: importing a domain role made in the PCD UI appeared to work, but the resource then
  managed a grant it could not remove, and destroy reported success while the grant stayed. **Upgrade note:** a
  `pcd_identity_role_assignment` imported from such a UI grant drops out of state at the next refresh, with a
  "Role assignment not found" warning, and the next plan proposes to create a direct grant next to it. Before
  applying, change that block's type to `pcd_identity_inherit_role_assignment` and import it with the same ID.

### Fixed

- `pcd_identity_project`: destroying a project with `is_domain = true` while it is enabled now succeeds. Keystone
  deletes such a project through its domain-delete path, which refuses an enabled domain with
  `403 Cannot delete a domain that is enabled, please disable it first`, so destroy now disables the project first,
  as terraform-provider-openstack does; before, the only way out was to apply `enabled = false` and then destroy.
  If the delete itself is refused after the disable, the error says the domain was left disabled. The destroy
  deletes everything in the domain — its projects, users, groups and identity providers — so, like
  `pcd_identity_domain`, the provider refuses to destroy or disable Keystone's `default` domain or the domain it
  authenticates into through this resource. `pcd_identity_domain` is now the preferred way to manage a domain.
  **Upgrade note:** before this release, destroying or replacing an enabled `is_domain` project failed and left the
  domain intact. It now deletes the domain and everything in it. Review any plan that destroys or replaces a
  `pcd_identity_project` with `is_domain = true` before applying it.

## [0.1.20] - 2026-10-14

### Added

- **`pcd_compute_aggregate`**, a resource and a data source for Nova host aggregates, which the PCD UI
  manages on its Host Aggregates page; it ports `openstack_compute_aggregate_v2`. `hosts` takes resmgr host
  UUIDs (`data.pcd_host.<name>.id`), because PCD names each compute host after that UUID, and `hosts` and
  `metadata` are authoritative: hosts and keys added outside Terraform are removed on the next apply. `zone`
  changes in place, but removing it replaces the aggregate, because Nova cannot clear an availability zone
  once set; in PCD it should be the hosts' cluster name. Adding a host waits up to five minutes for Nova to
  know it, which happens once the host's hypervisor role has converged; when the role is assigned in the same
  configuration, set `wait_until_converged = true` on it. The aggregates PCD keeps for its clusters, and the
  one named `compute`, cannot be managed or imported; to give a cluster's hosts scheduler metadata, create a
  separate aggregate in the cluster's zone. Aggregate names are unique in a region and cannot be a cluster's
  name. When importing an aggregate that has a zone, set `zone` to it first, or the plan replaces the
  aggregate. Managing aggregates needs an admin token.
- **`pcd_compute_service`** turns scheduling onto a hypervisor on and off, the PCD UI's Enable and Disable
  Scheduling, and puts a hypervisor in maintenance, the first half of the UI's Enable Maintenance Mode. It
  manages the host's existing `nova-compute` service, keyed by the host's resmgr UUID, and reads back changes
  made in the UI. `status = "maintenance"` disables the service with the reason the UI writes, so the UI shows
  the host in maintenance, and keeps a reason the UI already wrote. It moves no instances; the
  `pcd_compute_host_drain` action does. Destroying the resource enables scheduling again. On a cluster with one
  hypervisor, disabling it also stops most other VM operations there until it is enabled. Needs an admin token.
- The **`pcd_compute_host_drain` action** (Terraform 1.14 or later) moves every instance off a hypervisor in
  maintenance, the second half of the PCD UI's Enable Maintenance Mode: live migration for active and paused
  instances, cold migration (confirmed) for shut-off and suspended ones, to hosts the scheduler picks;
  `skip_powered_off` leaves shut-off instances where they are. It moves one instance at a time, checks that
  each one left, and fails naming those that did not, with Nova's reason; running it again moves what is left.
  It tags each instance with the maintenance ID first, so the UI's maintenance progress view tracks the move.
  An instance can land in another cluster; one managed by Terraform with `availability_zone` set then plans a
  replacement, so check the plan after a drain. On a host that still takes new instances it moves nothing and
  warns. It can be triggered from `pcd_compute_service.disabled_reason` with
  `condition = pcd_compute_service.<name>.status == "maintenance"`, so that only an entry into maintenance
  drains the host. Needs an admin token. Resources and data sources are expected to keep working on older
  Terraform versions.
- The **`pcd_compute_instance_migrate` action** (Terraform 1.14 or later) moves an instance to another
  hypervisor, the PCD UI's Migrate: live for active and paused instances and cold for shut-off and suspended
  ones (or as `mode` says), to a `host` you name or one the scheduler picks, and to another cluster with
  `availability_zone` (a shut-off or suspended instance, on a PCD whose compute API offers microversion
  2.101). It confirms a cold migration unless `confirm = false`, waits, and fails when the instance did not
  move, with Nova's reason, because Nova reports a failed migration only after accepting it. After a move to
  another cluster, set the instance's `availability_zone` to the new cluster, or the next plan replaces it.
  Needs an admin token. Resources and data sources are expected to keep working on older Terraform versions.
- **`user_id` on `pcd_compute_instance`**: the user who owns the instance in its project. Setting it gives the
  instance to that user in place, at create or later, through PCD's change-owner action, the PCD UI's Change
  Ownership; that needs an admin token, and the user must be allowed to create instances in the project (a
  user with the `member` or `admin` role normally is) and have instance quota left. Omitting it changes
  nothing: existing configurations plan no change, and the attribute reads back the current owner (in the plan
  of another change to the instance it shows as `(known after apply)`). If the owner change fails at create,
  the instance stays in state with its real owner and is marked tainted.

### Fixed

- `pcd_compute_instance`: a `metadata` value that is not known until apply, such as one that names a
  resource created in the same apply, no longer fails `terraform validate` and `terraform plan` with
  "Value Conversion Error". Validation still refuses the reserved `migration-priority` key and a `null` value;
  it no longer needs a value to be known.

### Documentation

- A **Failure domains guide** shows how to build what the PCD UI calls a stretched cluster: two
  `pcd_compute_aggregate` resources in a cluster's availability zone tagged `pf9_failure_domain` and
  `pf9_fd_label`, and the `pf9_failure_domain` metadata key that keeps an instance in one domain with the
  other as its fallback. It lists the checks the UI makes that Terraform does not, how hosts join a domain,
  and the order to remove domains in, with a runnable example under `examples/complete/failure-domains`.
- `pcd_cluster`: the `vm_high_availability` description now says that only `enabled` is sent and that other
  keys, such as `cooldown`, are not managed.

## [0.1.19] - 2026-10-12

### Added

- **`delete_on_termination` on `pcd_compute_volume_attach`**, the per-volume switch the PCD UI offers when it
  attaches a volume and in its volume-termination dialog: whether Nova deletes the volume when the instance is
  deleted. Changing it updates the attachment in place, without a detach. Leaving it unset leaves the flag
  alone: the provider sends nothing and reports what Nova holds, so upgrading changes no existing attachment,
  including one whose flag was set in the UI. Terraform detaches a volume before it destroys the instance, so
  the flag matters only when the instance is deleted outside Terraform. An instance's root volume is not
  covered: it comes from `pcd_compute_instance`, and Nova refuses to detach it.
- **`pcd_blockstorage_volume_transfer` and `pcd_blockstorage_volume_transfer_accept`**, which move a volume
  from one project to another, like the PCD UI's Transfer Volume and Accept Transfer actions. The first offers
  a volume from the project the provider signs in to and records the transfer's `auth_key`, which Cinder
  returns only once (it is sensitive and kept in state); destroying it before the offer is accepted cancels
  the offer. The second accepts the offer in the receiving project, through an aliased provider block that
  names that project with `tenant_id` or `tenant_name`, and Cinder moves the volume with all of its
  snapshots. An acceptance cannot be undone, so destroying the accept resource only removes it from state.
  The offer notices when it has been accepted and, with admin credentials in the offering configuration,
  stays in state instead of being offered again. After the transfer, replace the offering configuration's
  blocks for the volume, the offer and the volume's snapshots with `removed` blocks and import the volume
  where it now belongs; both resource pages show how. Encrypted volumes and transfers within one project are
  not supported.

### Changed

- `pcd_compute_volume_attach` now attaches, reads and updates attachments at compute API microversion 2.85
  instead of 2.1, so creating and reading an attachment need a compute API that serves 2.85, as every PCD
  release this provider targets does. As well as carrying `delete_on_termination`, this lets it attach
  multiattach volumes, which Nova refuses below 2.60 ("Multiattach volumes are only supported starting with
  compute API version 2.60"). The attachment keeps its `id`, which Nova stops returning only from 2.89.
- **`pcd_blockstorage_volume` retypes in place.** Changing `volume_type` now asks Cinder to retype the existing
  volume, as terraform-provider-openstack and the PCD UI's Retype action do, instead of destroying the volume,
  with its data, and creating an empty one. The new `volume_retype_policy` says whether Cinder may migrate the
  data to another storage backend: `never` (the default) or `on-demand`, which the PCD UI always uses. The
  apply waits for the retype and fails if Cinder keeps the old type, which it does when a retype it accepted
  cannot complete; Cinder also refuses at once to retype a volume that has snapshots. A volume retyped outside
  Terraform now plans a retype back to the configured type rather than a replacement. Give `volume_type` the
  type's name: Cinder reports types by name, so a type ID never matches.

## [0.1.18] - 2026-10-11

### Added

- **`pcd_compute_flavor_access`**, a new resource that grants one project access to one private
  flavor, as the PCD UI's "Edit Tenants" does. Nova keeps an access list only for a private flavor,
  so a grant on a public one is refused before the grant is sent: Nova would otherwise accept it,
  then report no access list, and the grant would disappear from state on every refresh. A grant
  that already exists (made in the UI, say) is adopted rather than failing the apply, so
  destroying the resource revokes it. A grant revoked outside Terraform is dropped from state on
  the next refresh and planned again; any other error reading the access list is reported
  instead. Needs the admin role. Same attributes (`flavor_id`, `tenant_id`) and import ID
  (`<flavor_id>/<tenant_id>`) as terraform-provider-openstack's
  `openstack_compute_flavor_access_v2`.
- **`pcd_images_image_access`**, a new resource for the owner's side of image sharing: it adds
  a project as a member of an image, as the PCD UI's image members list does. Glance accepts
  and serves members only while the image's `visibility` is `shared` (an image created without
  `visibility` gets that by default), and the provider says so when Glance refuses a member.
  The member project decides with `pcd_images_image_access_accept`; an admin can decide for it
  by setting `status` here instead, but never both for one membership. A membership that
  already exists, which Glance keeps when an image goes private and back, is adopted rather
  than failing the apply. Removing a member from an image that is no longer shared, which
  Glance refuses, drops the resource with a warning instead of blocking the apply; Glance keeps
  that membership, and it grants access again if the image is shared again. A refusal while the
  image is still shared, for example under a provider scoped to another project, is an error.
  Same attributes and import ID (`<image_id>/<member_id>`) as terraform-provider-openstack's
  `openstack_images_image_access_v2`.
- **`pcd_images_image_access_accept`**, a new resource for the member's side of image sharing: it
  accepts or rejects an image another project shared, as the PCD UI's "Accept Shared Images"
  does. Glance lets only the member project, or an admin, decide, so the resource runs under a
  provider scoped to the member project, typically a second `provider "pcd"` block with an
  `alias` and that project's `tenant_id` or `tenant_name` (both work). Give the alias literal
  values or variables: an auth setting unknown at plan time falls back to the `OS_*` environment
  without an error. With `member_id` omitted it uses the image's only visible member, and
  otherwise the provider's own project. Destroying it rejects the image, since a member cannot
  remove itself; a refusal is a warning when the image is no longer shared or visible, and an
  error while it is still shared and visible to the caller. Same attributes and import ID as
  terraform-provider-openstack's `openstack_images_image_access_accept_v2`; the import also takes
  a bare `<image_id>`.
- **`member_status` on the `pcd_images_image` and `pcd_images_image_ids` data sources**, which
  filters images shared with the project by the project's decision: `accepted`, `pending`,
  `rejected` or `all`. Glance lists only accepted shares by default, so this is how a project
  finds an image shared with it before accepting it. Glance applies the filter only to projects
  without the admin role. A configuration that also accepts the image should use `all`: once the
  share is accepted, `pending` no longer finds it.
- **`pcd_blockstorage_volume_type_access`**, a new resource that grants one project access to
  one private volume type, as the PCD UI's tenant list on a volume type does. Cinder grants no
  project access to a private type, not even the one that created it, so until now a type with
  `is_public = false` was usable only by admins; the `is_public` description of
  `pcd_blockstorage_volume_type` now points to the new resource. A grant that already exists is
  adopted rather than failing the apply, so destroying the resource revokes it. A grant revoked
  outside Terraform, or whose type was deleted or made public, is dropped from state on the next
  refresh, and destroying a grant on a type that has since become public succeeds with a
  warning. Needs the admin role. Same attributes and import ID (`<volume_type_id>/<project_id>`)
  as terraform-provider-openstack's `openstack_blockstorage_volume_type_access_v3`, whose refresh
  failed instead when the grant was gone.
- **`no_gateway` on `pcd_networking_subnet`**, the PCD UI's "Disable Gateway": `true` creates a
  subnet without a gateway or removes the gateway from an existing subnet in place, and `false`
  restores one in place, at `gateway_ip` when that is set and otherwise at Neutron's default
  (the network address + 1 for IPv4, the network address itself for IPv6). The plan shows the
  gateway the apply will produce. Left unset, the provider leaves the gateway as it is, so
  upgrading changes no existing subnet, and a gateway removed outside Terraform stays removed
  until the configuration says otherwise. Neutron refuses a gateway inside `allocation_pools`,
  and an IPv4 subnet created without a gateway has its default address in its pools when Neutron
  derives them, so restore such a gateway with a `gateway_ip` outside the pools or narrow the
  pools; Neutron also refuses to remove a gateway that a router interface holds. A subnet without
  a gateway attaches to a router through `port_id` on `pcd_networking_router_interface`, not
  `subnet_id`.
- **`pcd_compute_instance` data source**, which looks up an existing instance by `instance_id` or
  by exact `name` (in another project with `project_id`, for admins), including one Terraform
  does not manage, and reports its status, image, flavor, key pair, security groups, metadata,
  tags, addresses and, in `network`, each port with its network, MAC and fixed addresses, so a
  port can feed `pcd_networking_floatingip_associate`. The ports are listed oldest first, so
  `network` and `access_ip_v4` do not move between plans. Ports created in the same second, as
  an instance's ports at boot usually are, are ordered by port ID rather than boot order, so on
  an instance with several ports, select an entry by `uuid` or `name` rather than by index. A
  name that matches no instance, or several, is an error. Unlike terraform-provider-openstack's
  `openstack_compute_instance_v2` data source, it looks up by name, fills each network's `uuid`
  and `port`, and does not fail on statuses such as `SUSPENDED`; it has no `power_state` (use
  `status` or `vm_state`).

### Changed

- `pcd_networking_subnet`: `gateway_ip = ""` is now refused at plan time ("Invalid gateway_ip")
  unless `no_gateway = true` is set too. It never removed a gateway: on a new subnet Neutron
  assigned its default and the apply failed with "Provider produced inconsistent result after
  apply". A configuration that sets `gateway_ip = ""` without `no_gateway = true`, for example
  one written for an imported subnet without a gateway, worked before and now fails at plan:
  add `no_gateway = true`, which plans no change for a subnet that has no gateway. The
  `gateway_ip` description no longer says the default is the first address in the CIDR.

## [0.1.17] - 2026-10-09

### Added

- **`pcd_compute_instance_rebuild` action**, which reimages an instance with the image it already runs, as the
  PCD UI's Rebuild action does when the image is left unchanged. Nova erases the root disk and rewrites it from
  that image; the instance keeps its ID, its ports and IP addresses, its attached volumes, its metadata, its
  key pair and its user data. Run it once with `terraform apply -invoke=action.pcd_compute_instance_rebuild.<name>`,
  or from a `terraform_data` resource's `lifecycle { action_trigger { ... } }` to reimage whenever that
  resource's input changes. Nothing in state changes, so it can run any number of times; a stopped instance is
  stopped again afterward. An optional `region` names the region the instance is in; it defaults to the
  provider's region. Actions need Terraform 1.14 or later; resources and data sources are expected to keep
  working on older Terraform versions.
- **`pcd_compute_instance_snapshot`**, which takes a snapshot of an instance as an image, as the PCD UI's
  Snapshot action does, so a golden image can be captured and used in the same configuration. Create waits
  until the image is active and, for an instance that boots from a volume, until the Cinder volume snapshots
  the image refers to are available, so an instance booted from it right away works. Renaming is done in
  place. Destroy deletes the image and then those volume snapshots, and waits for them to go, so a root volume
  deleted in the same destroy is not left with snapshots. The image ID is the import ID. A volume-backed
  snapshot needs a Cinder backend that takes snapshots; the NFS driver needs `nfs_snapshot_support = true`.
  A snapshot is taken after any change to its instance in the same apply, and replacing the instance
  replaces its snapshot. An instance whose `image_id` refers to a snapshot is rebuilt in place, its root disk
  erased, whenever the snapshot is replaced (for example when `instance_id` changes); add
  `lifecycle { ignore_changes = [image_id] }` to that instance to keep it on the image it booted from.
- **`pcd_compute_instance_rescue`**, which keeps an instance in rescue mode while the resource exists, as the
  PCD UI's Rescue and Unrescue actions do: create boots the instance from a rescue image with its own disk
  attached for repair, and destroy returns it to `ACTIVE`. Without `rescue_image_id` Nova uses the instance's
  own image; an instance that boots from a volume needs a rescue image with the `hw_rescue_device` and
  `hw_rescue_bus` properties. Nova refuses changes to a rescued instance, and removing the resource unrescues
  the instance before Terraform changes it in the same apply. The rescue password Nova generates is not kept,
  as in the UI. Import takes the instance ID while the instance is rescued.

### Changed

- **`pcd_compute_instance` rebuilds in place when its image changes.** Changing `image_id` or `image_name`
  used to destroy the instance and create a new one; it now rebuilds the existing instance from the new
  image, as the OpenStack provider does and as the PCD UI's Rebuild action does. The root disk is still
  erased and rewritten, but the instance keeps its ID, its ports and IP addresses, its attached volumes, its
  metadata, its key pair and its user data, so nothing that refers to it is replaced. The plan shows this as
  `~ update in-place` where it used to show `-/+ destroy and then create replacement`: read an image change in
  a plan as a wipe of the root disk. To replace the instance instead, run
  `terraform apply -replace=pcd_compute_instance.<name>`, or keep the image ID in a `terraform_data` resource
  and list that resource in the instance's `lifecycle { replace_triggered_by = [...] }`. Nova rebuilds only an
  `ACTIVE`, `SHUTOFF` or `ERROR` instance with no task in progress; a paused, suspended or rescued instance is
  refused with a message that says what to change (with `power_state = "active"`, a paused or suspended
  instance is resumed first, in the same apply), and a stopped instance is stopped again after the rebuild.
  A rebuild onto the snapshot of an instance that boots from a volume is refused, because that image holds no
  disk data. Refresh now records the image the instance runs, so a rebuild done outside Terraform shows as
  drift and the next apply rebuilds the instance back to its configured image; with `image_name`, the name
  follows the new image. An import now records `image_id` too. An instance that boots from a volume is reimaged
  through its root `block_device`; see the next entry. **After upgrading, review the first plan:** an instance
  rebuilt outside Terraform before the upgrade (in the PCD UI, say) now plans an in-place rebuild back to its
  configured image, which erases its root disk. To keep the image it runs, change `image_id` or `image_name` in
  the configuration to match, or add `lifecycle { ignore_changes = [image_id, image_name] }`. When `image_id`
  is not configured, it shows as `(known after apply)` in the plan of any other change to the instance; its
  value does not change. The new image must be in the image library of the instance's host, or Nova leaves the
  instance in `ERROR`. An instance in `ERROR` is rebuilt before any `power_state` change in the same apply,
  since a rebuild is how Nova recovers it.
- **`pcd_compute_instance` reimages a root volume in place.** For an instance that boots from a volume written
  from an image, changing the `uuid` of the `block_device` with `boot_index = 0` and `source_type = "image"`
  used to replace the instance; it now rebuilds it, and Nova has Cinder rewrite the root volume from the new
  image (compute microversion 2.93). The volume, the instance ID, its ports and addresses, its other volumes,
  its metadata, key pair and user data are kept; the root volume's data is erased. The plan shows
  `~ update in-place`. Any other change to `block_device` still replaces the instance, and a root device with
  `destination_type = "local"` still forces replacement. Refresh does not read `block_device` back, so a
  reimage of the root volume done outside Terraform does not show as drift. The `pcd_compute_instance_rebuild`
  action now also reimages an instance that boots from a volume, with the image its root volume was last
  written from.

## [0.1.16] - 2026-10-08

### Added

- **`power_state` on `pcd_compute_instance`**: `active`, `shutoff`, `paused` or `suspended`, the steady
  states of the PCD UI's Start, Stop, Pause, Unpause, Suspend and Resume. Changing it starts, stops,
  pauses, unpauses, suspends or resumes the instance in place, and a new instance with a value other
  than `active` boots and is then put in that state. The attribute has no default: when a configuration
  leaves it unset, the provider never changes the instance's power state and only reports it (as
  `(known after apply)` in the plan of any other change to the instance), so upgrading changes nothing
  and an instance stopped in the UI stays stopped. (terraform-provider-openstack defaults its
  `power_state` to `active`, which restarts such instances; a configuration ported from it should set
  the value explicitly.) Every transition goes through `active`, as Nova requires (a paused instance is
  unpaused before it is stopped), and waits until Nova has finished each step; a step Nova accepts and
  then fails ends the apply at once with a pointer to the instance's action log. A flavor change on a
  paused or suspended instance unpauses or resumes it for the resize, which Nova refuses otherwise, and
  puts it back afterward, also when the resize fails. Nova also refuses to attach or detach network
  interfaces and volumes while an instance is suspended, so set `power_state` to `active` or `shutoff`
  before changing a `pcd_compute_interface_attach` or `pcd_compute_volume_attach` of such an instance.
  While Nova reports some other status, such as a reboot, a migration, a rescue or `ERROR`, the
  attribute keeps its last value and `status` shows the raw one; an apply that changes `power_state` on
  such an instance fails with an explanation instead of sending Nova a request it would refuse, and an
  apply that leaves `power_state` unchanged still applies its other changes.
- **The `pcd_compute_instance_reboot` action**, the provider's first Terraform action: a soft or hard
  reboot of an instance, the PCD UI's Reboot and Hard Reboot, that waits until Nova has finished it and
  fails unless the instance ends `ACTIVE`. A hard reboot also works on a stopped, paused, suspended or
  `ERROR` instance, which makes it the way to recover an instance in `ERROR`. Invoke it from a
  `lifecycle` `action_trigger` or once with `terraform apply -invoke=action.pcd_compute_instance_reboot.<name>`.
  Actions need Terraform 1.14 or later. Resources and data sources are expected to keep working on older
  Terraform versions; only a configuration that declares an action needs the newer version. An optional
  `region` names the region the instance is in; it defaults to the provider's region.
- **`fixed_ip_v4` in the `network` block of `pcd_compute_instance`**: the IPv4 address to request for
  that NIC when the instance boots, as the PCD UI's create wizard does with a Private IP. Until now a
  chosen boot address needed a separately managed `pcd_networking_port`. The attribute needs `uuid` in
  the same block, cannot be combined with `port`, and is checked at plan time; changing it replaces the
  instance, like any change to `network`. To add or remove a NIC on a running instance, with or without
  a fixed IP, use `pcd_compute_interface_attach`, whose description now names it as the equivalent of
  the UI's Add Network Interface and Remove Network Interface.

### Changed

- `pcd_compute_instance`: changing `security_groups` now adds and removes groups on the running
  instance instead of destroying and recreating it, as terraform-provider-openstack does. The same
  applies to drift: a group added or removed outside Terraform used to make the next apply replace an
  instance whose configuration sets `security_groups`, and now the apply restores the configured list
  in place. New groups are added before old ones are removed, so a swap never leaves the instance with
  fewer groups. The apply compares the configured list with the groups Nova reports at that moment, not
  with the state, so a saved plan or `-refresh=false` still ends with exactly the configured groups.
  When `security_groups` is not set, the provider leaves the groups alone, and the attribute shows as
  `(known after apply)` in the plan of any other change to the instance. Nova applies each change to
  every port of the instance; the attribute's description
  explains what that means for a NIC attached later, for a NIC without port security or without an IP
  address, and for groups managed per port, and the `pcd_networking_port_secgroup_associate` example now
  shows how to manage groups per NIC instead. A configuration that sets `security_groups` together with
  `network.port` now gets a plan-time warning, because Nova does not apply the list to a pre-created port.
  An empty list also applies to a new instance: the `default` group Nova adds at boot is removed.

### Fixed

- `pcd_compute_instance`: resizing a stopped instance no longer waits 30 minutes for it to become
  `ACTIVE` and then fails the apply. Nova leaves such an instance stopped after the resize, and the
  provider now waits for the status the instance had before it, after the confirm and after a revert
  alike. A resize that Nova accepts and then cannot carry out, most often because no host has room
  for the new flavor, now fails as soon as the instance settles back, with a pointer to the
  instance's action log (`openstack server event list`), instead of after 30 minutes. A resize that
  the cloud confirms on its own (Nova's `resize_confirm_window`) before the provider confirms it
  counts as done. An apply interrupted while a resize was in flight no longer leaves that resize
  unconfirmed: the next apply confirms it.
- `pcd_compute_interface_attach`: destroy now waits, for up to 10 minutes, until Nova has detached the
  interface, sending the detach again while the interface is still listed. Nova answers the detach
  request before it acts on it, so a port, subnet or network removed in the same apply could still be
  in use when Terraform reached it, and an interface the guest never released was reported as detached.
  Such a destroy now fails with an error after the 10 minutes instead of reporting success.

## [0.1.15] - 2026-10-07

### Fixed

- **`region` on a resource or data source now takes effect.** It was documented as the region to manage the
  object in, but every request went to the provider's region. A resource whose `region` named another region
  was created, read, updated, and deleted in the provider's region while its state recorded the other one; a
  data source looked its object up in the provider's region; and the three quota resources wrote every
  region's quota to the provider's. Each resource and data source now reaches its own region, and the
  provider's region when `region` is unset. Changing a resource's `region` now replaces it, since an object
  cannot move between regions. `endpoint_overrides` applies to the provider's region only; a resource in
  another region uses that region's catalog endpoint. Configurations that leave `region` unset, or set it to
  the provider's region, plan no changes after the upgrade.

  **Upgrade note:** earlier versions created a resource whose `region` named another region in the provider's
  region instead. After the upgrade, its refresh looks for it in the region its state records: the refresh
  fails if that region has no endpoint for the service, and if the region exists but does not hold the
  object, Terraform drops the entry and the next apply creates a new object there, leaving the original
  behind. To keep such an object where it is, remove its entry with `terraform state rm` and import it again
  with `region` unset or set to the provider's region.
- **Setting `tenant_id` no longer fails to authenticate when a domain is also set.** The provider sent the
  project ID together with a domain from `project_domain_id` or `project_domain_name`, falling back to
  `user_domain_id` or `user_domain_name` and their `OS_*` variables, and the request failed before reaching
  Keystone with "ProjectID must be supplied alone in a Scope". Most setups name a user domain, so a provider
  block or alias that set `tenant_id` could not authenticate. A project ID is now sent on its own, and a domain
  is sent only with `tenant_name`. When both a project ID and a name are set, the ID is used; before, an
  environment exporting both `OS_PROJECT_ID` and `OS_PROJECT_NAME` failed with "You must provide at most one of
  ProjectID or ProjectName in a Scope". The project ID and name are now taken together from the first source
  that sets either one: the provider block, then the environment, then `clouds.yaml`. A provider block or alias
  that sets `tenant_name` therefore no longer fails when `OS_PROJECT_ID` or `OS_TENANT_ID` is exported, or when
  its `clouds.yaml` entry has a `project_id`, and it scopes to the project it names.
- **A step that fails after a create no longer loses the object or saves an entry with no ID.** When the
  service had already created the object and a later step failed (setting tags, deleting a security group's
  default rules, setting a flavor's extra specs, or reading the object back), the provider either left the
  object out of state or saved a tainted entry with no ID and unknown values, which Terraform reported as
  "Provider returned invalid result object after apply". Either way Terraform lost track of an object that
  still existed, and the next apply created another. The object is now recorded with its ID as soon as the
  service accepts it, and the apply returns the step's error, so Terraform marks it tainted: the next apply
  replaces it, and a destroy deletes it. A read-back that finds the object already gone is now an error; the
  networking resources other than the QoS ones, and `pcd_keymanager_container`, used to ignore it. This covers
  `pcd_networking_secgroup`, `pcd_networking_subnet`, `pcd_networking_router`, `pcd_networking_network`,
  `pcd_networking_port`, `pcd_networking_floatingip`, `pcd_networking_qos_policy`,
  `pcd_networking_qos_bandwidth_limit_rule`, `pcd_networking_qos_dscp_marking_rule`,
  `pcd_networking_qos_minimum_bandwidth_rule`, `pcd_keymanager_container`, and `pcd_compute_flavor`. A 502 on
  the read-back of a new security group, for example, left exactly such an entry.
- **A state entry with no ID no longer crashes the provider.** Refreshing such an entry sent a read to the
  service's collection URL. For `pcd_networking_secgroup`, `pcd_networking_subnet`, `pcd_networking_router`,
  the four QoS resources, `pcd_lb_loadbalancer`, `pcd_lb_listener`, `pcd_lb_pool`, `pcd_lb_member`, and
  `pcd_lb_monitor`, the answer decoded to nothing and the plugin crashed on every plan, apply, and destroy. For
  `pcd_networking_network`, `pcd_networking_port`, `pcd_networking_floatingip`, `pcd_keymanager_container`,
  `pcd_keymanager_secret`, `pcd_dns_zone`, and `pcd_dns_recordset`, the refresh silently saved the entry back
  with an empty ID, and every later replace or destroy sent its delete to the collection URL and failed. A
  refresh now removes an entry with no ID, with a warning and without contacting the service, and a destroy
  run with `-refresh=false` skips it. Terraform does not show the refresh warning during `terraform destroy`.
  Provider v0.1.14 and earlier wrote such entries (for `pcd_dns_zone`, `pcd_dns_recordset`,
  `pcd_keymanager_secret`, and `pcd_lb_loadbalancer`, v0.1.13 and earlier), and a failed create could also
  leave no entry at all, so the object it made may still exist: find it by name (a floating IP by its address,
  a QoS rule by its policy) and delete it, or import it. On these resources, the three quota resources,
  `pcd_compute_flavor`, and the two route resources, a read whose answer lacks the object is now an error,
  instead of a crash or an entry with an empty ID.
- **An update whose read-back fails keeps the previous state**, so the next plan retries the update, on
  `pcd_networking_secgroup`, `pcd_networking_subnet`, `pcd_networking_router`, `pcd_networking_network`,
  `pcd_networking_port`, `pcd_networking_floatingip`, `pcd_networking_floatingip_associate`, the four QoS
  resources, the five load balancer resources, `pcd_dns_zone`, `pcd_dns_recordset`, and `pcd_compute_flavor`,
  and a read-back that finds the object gone is now an error. Before, the update could write unknown values,
  such as `stateful` on `pcd_networking_secgroup`, `enable_snat` on `pcd_networking_router`, `shared`,
  `external`, `port_security_enabled`, and `mtu` on `pcd_networking_network`, `status` and `all_fixed_ips` on
  `pcd_networking_port`, `status` and `router_id` on `pcd_networking_floatingip`, `backup` on
  `pcd_lb_member`, and `extra_specs` on `pcd_compute_flavor`.
- `pcd_lb_listener`, `pcd_lb_pool`, `pcd_lb_member`, and `pcd_lb_monitor` are recorded once their load
  balancer is `ACTIVE` again after the create, so a failed read-back keeps the child in state with its ID, and
  a read-back that finds the child gone is now an error. A child whose load balancer does not return to
  `ACTIVE` after the child's create request (it enters `ERROR`, cannot be polled, or the 10-minute wait runs
  out) is still not recorded: Octavia refuses to delete a child while its load balancer is in `ERROR`, so a
  recorded child could never be destroyed. Setting `max_retries` lets that wait ride out a failed poll. An
  empty `loadbalancer_id` or `pool_id` now fails with an error instead of crashing the provider.
- `pcd_cluster_blueprint` and `pcd_cluster` are recorded right after the create request. A blueprint whose
  `vnc_floating_ip` update fails after its create now stays in state, so the next apply replaces it; before,
  Terraform forgot a blueprint PCD kept. A failed read-back after the create keeps its warning, but the
  attributes PCD has not reported yet are saved as null instead of unknown, so the create succeeds and the next
  refresh fills them in; before, Terraform rejected the unknown values and marked the blueprint or cluster for
  replacement. After an update, `pcd_cluster_blueprint`, `pcd_cluster`, and `pcd_host_config` (`gpu_pci`)
  likewise save null instead of unknown when the read-back fails.
- `pcd_networking_floatingip_associate` and `pcd_networking_router_interface` record the association or
  interface with its ID before reading it back, so a failed read-back returns its error with a fully known
  entry, which Terraform taints and the next apply replaces. Before, the apply failed with "Provider returned
  invalid result object after apply" for the attributes the read-back would have filled, and
  `pcd_networking_router_interface` hid the read-back's own error. `pcd_networking_router_interface` now also
  reports a failed read of its port during refresh, instead of keeping its state as if the read had worked.
- `pcd_networking_quota`, `pcd_compute_quotaset`, and `pcd_blockstorage_quotaset` refuse an import ID without
  a project, such as `/region-one`; importing `pcd_networking_quota` that way crashed the provider.
  `pcd_networking_router_route` and `pcd_networking_subnet_route` refuse an empty `router_id` or `subnet_id`
  at plan time, instead of crashing the provider during apply.
- **`max_retries` now takes effect.** It was documented to retry transient errors but did nothing. When it is
  set above 0, the provider retries a `GET`, `HEAD`, or `DELETE` request that fails with HTTP 429, a 5xx
  status, or no response (a dropped or refused connection), waiting 1 second before the first retry and
  doubling the wait up to 30 seconds. `POST`, `PUT`, and `PATCH` requests are never retried, because the
  service may already have acted on them, and neither are the requests that authenticate the provider or a
  request that failed because the endpoint's TLS certificate is not trusted, the endpoint does not speak TLS,
  or its host name does not resolve. The default stays 0.
- **A success answer without the object no longer crashes the provider.** When a service answered a create
  with a success status but a body that lacked the object, the provider crashed and the whole apply failed.
  The same happened when the answer to a status poll lacked the object, in the waits for a DNS zone or
  recordset, a Key Manager secret, or a load balancer that is settling or being deleted, and in the lookups of
  a listener's load balancer and of the current user for `pcd_identity_application_credential`. Such an
  answer is now an error. This covers the creates of `pcd_networking_secgroup`,
  `pcd_networking_secgroup_rule`, `pcd_networking_router`, `pcd_networking_subnet`, the four QoS resources,
  the five load balancer resources, `pcd_compute_flavor`, `pcd_compute_volume_attach`,
  `pcd_compute_interface_attach`, `pcd_compute_servergroup`, `pcd_compute_keypair`, `pcd_identity_project`,
  `pcd_identity_group`, `pcd_identity_role`, `pcd_identity_user`, `pcd_identity_application_credential`,
  `pcd_blockstorage_snapshot`, `pcd_images_image`, `pcd_dns_zone`, `pcd_dns_recordset`,
  `pcd_keymanager_secret`, and `pcd_keymanager_container`. The service may still have created the object, so
  look for it by name and delete or import it.
- **A refresh, update, or data source read whose answer lacks the object no longer crashes the provider.** A
  success answer whose body lacked the object crashed the plan or apply in the refresh of
  `pcd_networking_secgroup_rule`, `pcd_identity_project`, `pcd_identity_group`, `pcd_identity_role`,
  `pcd_identity_user`, `pcd_identity_application_credential`, `pcd_compute_servergroup`, `pcd_compute_keypair`,
  `pcd_compute_volume_attach`, `pcd_compute_interface_attach`, `pcd_blockstorage_snapshot`, and
  `pcd_images_image`; in the updates of `pcd_identity_project`, `pcd_identity_group`, `pcd_identity_role`,
  `pcd_identity_user`, `pcd_blockstorage_snapshot`, and `pcd_images_image`; in the waits for a snapshot to
  become available or be deleted and for an image to become active, and the checksum check after an image
  upload; and in the `pcd_identity_project`, `pcd_identity_group`, `pcd_identity_role`, `pcd_identity_user`,
  `pcd_compute_flavor`, `pcd_compute_keypair`, `pcd_blockstorage_snapshot`, `pcd_images_image`,
  `pcd_networking_router`, `pcd_networking_subnet`, `pcd_networking_secgroup`, `pcd_networking_qos_policy`,
  `pcd_lb_loadbalancer`, `pcd_dns_zone`, and `pcd_keymanager_secret` data sources when they look the object up
  by its ID, name, or reference, and in the `pcd_identity_auth_scope` data source for a token answer without its
  user. Such an answer is now an error. A refresh keeps the object in state, since it may still exist; a 404
  still removes it. The `pcd_dns_zone` and `pcd_keymanager_secret` data sources also report an error, instead of
  saving empty values, when the answer to their lookup by ID or reference is an object with no fields.
- `pcd_networking_secgroup` now sends a change to `stateful`. Before, the update left the group's flag as it
  was, and the apply failed with "Provider produced inconsistent result after apply". A change to
  `delete_default_rules` now replaces the group, as documented; before, it planned an in-place update that did
  nothing. An imported group, whose `delete_default_rules` is unset in state, is not replaced on its first plan.
- `pcd_networking_secgroup_rule` is replaced when `port_range_min` or `port_range_max` changes. Neutron cannot
  change a rule, so the in-place update planned before sent nothing: state took the new port while the rule
  kept the old one, and every later plan showed the same change.
- `pcd_networking_floatingip_associate` no longer sends the old port's address when `port_id` changes and
  `fixed_ip` is unset, which Neutron refused. The floating IP maps to the new port's first address, as it does
  on create.
- An update of a `pcd_networking_router` whose configuration leaves `enable_snat` unset no longer resends the
  router's gateway, which made Neutron reset SNAT to its default: renaming a router with SNAT off turned it on.
- `pcd_cluster_blueprint` no longer fails a create or update with "Provider returned invalid result object
  after apply" when its `virtual_networking` block leaves a setting such as `vnid_range` unset. The setting
  takes PCD's value. An update now also sends the blueprint's current value for such a setting; before, it
  sent `false` for an unset `enabled` and an empty `vnid_range`.
- A `pcd_compute_flavor` update retried with `-refresh=false` after a failed one no longer fails on an extra
  spec the failed update had already deleted.
- An update of a `pcd_dns_zone` no longer fails with "Provider produced inconsistent result after apply" when
  Designate increments the zone's serial. An update now plans `serial` as known after apply.
- Renaming a `pcd_blockstorage_snapshot` whose configuration leaves `metadata` unset no longer fails with 400
  "Missing required element 'metadata'" after the rename has gone through; the update leaves the snapshot's
  metadata alone. `metadata = {}` now clears the metadata of a `pcd_blockstorage_snapshot`, which failed with
  the same 400, and of a `pcd_blockstorage_volume`, which kept the old metadata and failed the apply with
  "Provider produced inconsistent result after apply".
- Destroying a `pcd_blockstorage_volume_backup` on a cloud without a backup service now reports Cinder's
  error and keeps the backup in state. Cinder answers that delete with 404 "Service cinder-backup could not be
  found", and the provider took the 404 for a backup already gone, so the destroy reported success and
  Terraform forgot a backup that still existed.
- An update of a `pcd_cluster_blueprint` no longer drops the blueprint's image library stores
  (`imageLibraryStores` and `defaultImageLibraryStore`), which the provider does not manage; PCD replaces the
  whole blueprint on an update. On a region whose hosts hold the image library role, PCD refused that removal,
  so every update failed. The update now starts from the stored blueprint.

## [0.1.14] - 2026-09-20

### Added

- **`mtu` on `pcd_networking_network`**, and as a computed attribute of the matching data source, so a
  configuration can state the MTU a network should have instead of accepting the one PCD derives. PCD gives a
  network created through its API an MTU from the region's own Neutron configuration — on Community Edition
  2026.4, 9000 for flat and VLAN networks and 8942 for Geneve, values no PCD setting can change per region —
  while the PCD UI sends an MTU of its own, so the same network made in the UI differs. When the host's
  interface carries less than that, the mismatch is silent: instances lease addresses, answer ping and serve
  ordinary TCP, while larger datagrams are dropped on the way out of the host with nothing in any log.
  Measured on a Community Edition 2026.4 lab whose NIC runs at 1500: a guest configured by DHCP at MTU 9000
  reached another instance on the same host at every size up to 8000 bytes, but off the host it lost 100% of
  packets from 1473 bytes upward while 1472 passed, and the hypervisor logged
  `enp1s0: dropped over-mtu packet: 8028 > 1500`. Leaving the attribute unset keeps PCD's default, so existing
  configurations are unaffected. An MTU cannot be cleared back to that default once set, and instances already
  attached keep the MTU they booted with until they are hard rebooted. The Community Edition example takes a
  `network_mtu` variable (unset by default) and its guide explains how to compare the two values.

### Fixed

- `pcd_compute_instance`: an instance whose build fails after Nova accepts it (status `ERROR`,
  seen on Community Edition as `PortBindingFailed`) now stays in state, and so does one whose boot
  times out or whose apply is interrupted while it boots. The apply still fails with the Nova
  fault, and Terraform marks the instance tainted, so the next apply deletes and recreates it and
  a destroy deletes it. Before, the failed apply left no state: Terraform lost track of a server
  Nova kept, the next apply booted a second one, and the first had to be deleted through the API.
  The attributes Nova had not reported when the build failed are saved empty until the next
  refresh. Verified on a Community Edition 2026.4 lab, against a server that failed to schedule.
- `pcd_images_image`: a create with `image_source_url` now fails as soon as Glance reports the
  web-download import failed, instead of polling for the full 30 minutes and reporting only a
  timeout. A failed import leaves the image in `queued`, not `killed`, and records the stores it
  could not write in the image's `os_glance_failed_import` property; the provider reads that
  property and reports the store names, the status Glance left the image in, and where the
  underlying reason is recorded — the Glance import task, which needs the admin role to read, and
  the `glance-api` log. Observed on Community Edition 2026.4 with the Cinder service disabled,
  where the store could not create a volume and the apply spent half an hour printing
  `Still creating...`. The image a failed create made is now deleted, matching what the provider
  already does when the upload or the import request itself fails, and dropped from Terraform
  state along with it, so a retry no longer needs a manual `openstack image delete`. If that delete
  is itself refused — a `protected` image, say — the image stays in state instead, tainted so the
  next apply or a destroy retries the deletion. A create that times out still leaves the image in
  place, because the import may yet finish, and its message now names the stores Glance was still
  importing into.
- `pcd_blockstorage_volume`, `pcd_blockstorage_snapshot`, `pcd_blockstorage_volume_backup`, and
  `pcd_images_image`: an object the service accepts and then fails to finish (Cinder status
  `error`, Glance status `killed`) now stays in state, and so does one whose create wait times out
  or whose apply is interrupted. The apply still fails with the service's reason, and Terraform
  marks the resource tainted, so the next apply deletes and recreates it and a destroy deletes it.
  Before, the failed apply left no state: Terraform lost track of an object the service kept, the
  next apply created a second one, and the first had to be deleted through the API. The attributes
  the service had not reported yet are saved empty until the next refresh. A create wait that times
  out leaves the Cinder object in `creating`, where Cinder may refuse the delete; because the
  object is now tainted, that refusal blocks the next apply, not only a destroy, until it is
  cleared by hand — the correct behavior for a tainted resource, not a regression.
- `pcd_images_image`: an apply interrupted while the image data is uploading no longer leaves a
  `queued` image in Glance with nothing in state. When an upload or an import request fails, or
  when Glance later reports the import itself failed while `Create` was waiting for the image to
  go active, the provider still deletes the image it created, but it now keeps the image in state
  if that deletion fails, so a destroy or the next apply retries it instead of the image being left
  behind.
- `pcd_dns_recordset`: a recordset whose create wait fails now stays in state. Designate keeps
  a recordset that reaches `ERROR`, and it keeps one abandoned by a ten-minute timeout or an
  interrupted apply. The apply still fails with Designate's reason, and Terraform marks the
  recordset tainted, so the next apply deletes and recreates it and a destroy deletes it.
  Before, the failed apply left no state: Terraform lost track of a recordset Designate kept,
  the next apply posted a second one with the same name and type, and Designate refused it as
  a duplicate until the first was deleted through the API by hand. The attributes Designate had
  not reported yet — `ttl`, `description`, `status`, and `region` — are saved empty until the
  next refresh.
- `pcd_dns_zone`: a zone whose create wait gives up now stays in state. Designate keeps a zone
  whose build fails (status `ERROR`), and it keeps one abandoned in `PENDING` by a ten-minute
  timeout or an interrupted apply. The apply still fails with the Designate status, and Terraform
  marks the zone tainted, so the next apply deletes and recreates it and a destroy deletes it.
  Before, the failed apply left no state: Terraform lost track of a zone Designate kept, the next
  apply created a second one with the same name, and the first had to be deleted through the API.
  The attributes Designate had not reported when the build failed are saved empty until the next
  refresh. Destroying such a zone also used to fail: the delete wait treated `ERROR` as a delete
  failure on its very first poll, even though the `DELETE` had already been accepted, so the
  destroy reported an error and kept the zone in state. It now polls through an `ERROR` the delete
  inherited and reports one the zone enters while being deleted, and a delete that times out names
  the last status it saw.
- `pcd_keymanager_secret`: a secret Barbican accepts and then never brings to `ACTIVE` now
  stays in state, and so does one whose apply is interrupted while the provider waits for it.
  The apply still fails with Barbican's reason, and Terraform marks the secret tainted, so the
  next apply deletes and recreates it and a destroy deletes it. Before, the failed apply left no
  state: Terraform lost track of a secret Barbican kept, the next apply created a second one,
  and the first had to be deleted through the API by hand. A secret created without a payload is
  never waited on, but it is now recorded as soon as Barbican returns its reference, so an apply
  that fails before the read-back no longer loses it either. The attributes Barbican had not
  reported yet are saved empty until the next refresh.
- `pcd_lb_loadbalancer`: a load balancer Octavia accepts and then fails to build (provisioning
  status `ERROR`) now stays in state, and so does one whose create wait times out or whose apply is
  interrupted while it builds. The apply still fails with Octavia's reason, and Terraform marks the
  load balancer tainted, so the next apply deletes and recreates it and a destroy deletes it.
  Before, the failed apply left no state: Terraform lost track of a load balancer Octavia kept, the
  next apply created a second one, and the first had to be deleted through the API. The attributes
  Octavia had not reported yet are saved empty until the next refresh. Destroying such a load
  balancer also used to fail: the delete waiter treated the `ERROR` status the create had abandoned
  it in as a delete failure and gave up on its first poll, every time, so the only way out was
  `terraform state rm`. It now polls past that status, and reports a delete failure only once the
  load balancer has been seen leaving `ERROR` — the case where Octavia really did fail the delete
  still fails fast, with the same message. A load balancer Octavia reports as `DELETED` rather than
  answering 404 is now taken as deleted instead of polled for the full ten minutes. A create wait
  that times out leaves the load balancer in `PENDING_CREATE`, which Octavia refuses to delete;
  because the load balancer is now tainted, that refusal blocks the next apply, not only a destroy,
  until Octavia settles it.
- `pcd_lb_listener`, `pcd_lb_pool`, `pcd_lb_member`, and `pcd_lb_monitor`: destroying one of
  these no longer treats the root load balancer's own status as the child's failure. Each
  delete waited for the root to reach `ACTIVE`, both before and after issuing its own delete,
  and failed immediately — before the child's `DELETE` was ever sent — if the root was already
  in `ERROR`; the same wait also reported a delete as failed if the root moved to `ERROR` only
  after that delete's `204` came back — accepted, not done — because Octavia's own revert path
  marks a failed child `ERROR` and returns the load balancer to `ACTIVE` to unlock it, so a root
  left in `ERROR` here never means that delete failed, though the resource stayed in state
  anyway. Both waits now stop once the root leaves its transient `PENDING_*` statuses, treating
  `ACTIVE`, `ERROR`, `DELETED`, and a 404 as settled. Octavia still refuses a child's `DELETE`
  while the root remains in `ERROR` — that has not changed, and cannot from this side — but the
  refusal is now reported by the child's own delete call, a 409 naming the load balancer to
  repair or delete before retrying the destroy, rather than a delete that failed earlier without
  Octavia ever seeing it. A pool, member, or monitor whose parent load balancer had already been
  cascade-deleted could also never leave state before: resolving the parent 404ed and the delete
  failed before it discovered the child was already gone. That parent lookup now treats a 404 as
  the parent being gone and lets the child's own delete proceed.

### Documentation

- The [Community Edition guide](docs/guides/community-edition.md) and the example's README now say
  what a destroy leaves behind on the host, in a new "Before onboarding the host again" section:
  the OVS bridges that keep the management address on `br-tun` and leave the interface bare, so the
  resource manager — which resolves the host configuration's interfaces by name in its own
  inventory — refuses the next `pcd_host_config_assignment` with `404 HostIntfIpNotFound`; and the
  `cinder-volume` service that the persistent-storage deauthorization disables and re-assignment
  does not re-enable, which sends every new volume to `error` and fails the next apply on
  `pcd_images_image`, whose import the store cannot complete. The section gives the commands for
  both, how to confirm they took, and the orphans a failed apply leaves outside Terraform state.
  Verified on a Community Edition 2026.4 lab.
- **The Community Edition example's tenant networks boot.** Its blueprint used a VLAN underlay,
  which makes every tenant network a VLAN on the physical-network label of the tunneling
  interface. resmgr keeps a label after the host configuration that defined it is deleted and
  gives the VLAN range to only one of the labels it has on the tunnel bridge, so in a region where
  another host configuration had come and gone, tenant networks landed on a label the host did not
  map and instances failed with `PortBindingFailed`. The example now sets
  `underlay_type = "geneve"`: tenant networks are overlays on the tunneling interface and need no
  label and no VLANs on the switch. The guide explains both underlays. For a region already
  running the example, `underlay_type` is an in-place update rather than a replacement, and the
  tenant networks that already exist as VLANs keep their segmentation — the change applies to
  networks created after it.
- `pcd_cluster_blueprint`: `underlay_type` lists the values resmgr accepts (`vlan`, `vxlan`,
  `geneve`); it said `vlan` or `other`.

## [0.1.13] - 2026-09-19

### Added

- `pcd_networking_network` gains `dns_domain` (PCD-9926): the Designate zone that ports on the
  network publish records to. It defaults to `""`, so omitting it removes an association: add the
  attribute to the configuration of any network whose zone was set outside Terraform before the
  first apply with this version, or that apply clears it. The `pcd_networking_network` data source
  reports it.
- `pcd_networking_subnet` gains `dns_publish_fixed_ip` (PCD-9945), the per-subnet opt-in that
  publishes fixed IPs into the network's zone on tenant and external networks; a network with
  `external = true` publishes nothing until at least one subnet sets it, and a provider network
  that is not external publishes without it. It defaults to `false`, so omitting it turns
  publishing off: add the attribute to the configuration of any subnet whose flag was set outside
  Terraform (the PCD UI has the checkbox) before the first apply with this version, or that apply
  clears it. The data source reports it.
- New `pcd_dns_pools_config` data source (PCD-9943): renders a Designate `pools.yaml` from typed
  attributes and validates it when Terraform reads it, at plan time for inputs known at plan (NS
  names end in a dot, hosts are IP literals, ports are in range, bind9 and pdns4 options match the
  target type), replacing the page of variable validation a pool configuration otherwise needs.
  `yaml` is sensitive (pdns4 API tokens), and so is `id`, its SHA-256; `id` changes with the
  content, so it can trigger delivery to the hosts that carry the `dns` role. It warns about master
  addresses longer than 32 characters, which Designate 2024.1 cannot store for zones (PCD-9946).
  PCD offers no API for pool targets, so the file still has to reach the host; the DNS guide shows
  a delivery.
- `pcd_host_cluster_role` gains `settings` for the `dns` role (PCD-9948): overrides for
  `pf9-designate`'s settings, such as `listen = "[::]:5354"` to serve zone transfers over IPv6,
  applied through the resource-manager v1 role API after the cluster role is assigned and again
  whenever it is re-assigned. Only the listed keys are managed. A create with `settings` waits for
  the role to converge before writing them, whether or not `wait_until_converged` is set.

### Documentation

- A [DNS guide](docs/guides/dns.md) and a runnable example under `examples/complete/dns/`: the
  `dns` role, a BIND9 pool rendered by `pcd_dns_pools_config` and delivered to the host, a zone, a
  network bound to it, a subnet that publishes, and an instance whose record appears in the zone.
  Validated end to end on a Community Edition 2026.4 lab.

## [0.1.12] - 2026-09-17

### Added

- **`pcd_host` data source** (PCD-9799). Resolves a host's resource-manager UUID from the hostname
  its host agent reports, so `host_id` on `pcd_host_config_assignment`, `pcd_host_cluster_role`,
  and `pcd_host_role` no longer has to be copied out of the UI or `/etc/pf9/host_id.conf`. The
  match is exact (hosts usually report their fully qualified name), and a miss lists the hostnames
  the resource manager knows. The data source also exposes the host's cluster `roles`, its
  `host_config_id`, and whether it is `responding`.

### Changed

- `pcd_host_config`: a create or update that resmgr refuses for a reason the provider recognizes
  now reports the attribute to fix, with the resmgr message, instead of the raw HTTP body. Probed
  on Community Edition 2026.4,
  resmgr requires `cluster_name` (404 `ClusterBlueprintNotFound` for a missing or unknown
  blueprint), the management, VM console, host liveness, tunneling, and image library interfaces
  (400 `HostconfBadConfigInput`; the live-migration interface is optional), at least one
  `network_labels` entry with one of them on the tunneling interface, and at most one label per
  interface within a configuration (409 `HostIntfConflict`), and it enforces the tunneling-label
  and one-label-per-interface rules on updates as well. The schema is unchanged, so the server
  keeps the last word on a release that relaxes a rule; the resource and attribute descriptions
  state the rules.
- `pcd_host_config`: an empty `name` is refused at plan time instead of reaching resmgr, which
  accepts a host configuration named `""` (probed on Community Edition 2026.4). `name` is also the
  attribute a replacement is keyed on.

### Fixed

- `pcd_host_config`: the changes resmgr refuses on an existing host configuration now plan a
  replacement instead of an in-place update that fails with 400 (PCD-9803). Changing the interface
  an existing `network_labels` entry maps to (the report: a bond renamed under a physnet), renaming
  the configuration, and changing its `cluster_name` are all refused
  (`HostconfUpdateFail: Changing ... is not allowed`, probed on Community Edition 2026.4), so an
  apply carrying any of them failed until the resource was renamed to force a recreate. Terraform
  now destroys and recreates the configuration itself, and a `pcd_host_config_assignment` that
  references it is replaced with it: unassign, delete, create, assign, so the host is briefly
  without a host configuration. Adding or removing a label and changing an interface remain
  in-place updates, which resmgr accepts. An assignment made outside Terraform still blocks the
  delete, with the existing guard's instructions. A configuration that never sets `network_labels`
  or `cluster_name` now keeps the server's values across unrelated changes; before, an unrelated
  change planned them unknown and left the labels out of the update request, which resmgr answers
  with 500. That carries the values through in-place updates only: a replacement recreates the
  host configuration from the Terraform configuration alone, so set every attribute resmgr
  requires even after an import.

### Documentation

- The `pcd_host_config_assignment`, `pcd_host_cluster_role`, and `pcd_host_role` examples resolve
  the host with `pcd_host` instead of a pasted UUID, the Importing guide points configurations at
  the data source, and the Community Edition example and guide take `host_name` instead of
  `host_id`. The `pcd_host_config` example sets `cluster_name`, every interface (live migration is
  optional), and a label on the tunneling interface, which resmgr requires when a configuration
  is created.

### Security

- Bumped the indirect `google.golang.org/grpc` dependency to 1.83.2 (GHSA-2v4p-qf9q-27wj: a crash
  in gRPC-Go xDS servers on requests missing the `:authority` and `Host` headers). As with the
  previous gRPC advisories, the provider's gRPC server only ever serves the local Terraform CLI
  over a private channel and runs no xDS server, so exposure was minimal.

## [0.1.11] - 2026-09-04

### Fixed

- `pcd_host_cluster_role`: importing a role no longer leaves a permanent `wait_until_converged`
  diff. Import set only `id`, `host_id` and `role`, so the flag stayed null and the schema
  default planned `null -> false` on every imported role; applying that re-PUT the role
  assignment to resmgr for a change resmgr never sees. Import now writes the default, and an
  update whose only change is `wait_until_converged` stores the value without calling resmgr and
  does not wait for convergence — including a `false -> true` flip on an already-assigned role,
  which previously PUT the role again and then waited. To block on an already-assigned role,
  taint it or run `terraform apply -replace`. `host_cluster` and `backends` are still not read
  back, so a configuration that sets them on an imported role plans the update it always did.

### Documentation

- **Every import now says where its ID comes from** (PCD-9784). Each resource's Import section
  names the `pcdctl` command (or resource-manager call) that prints the ID it needs, and a new
  [Importing guide](docs/guides/importing.md) covers CLI setup, `terraform import` versus
  `import` blocks with generated configuration, a per-resource lookup table, the resmgr host
  UUID, and a worked blueprint import.
- **A runnable Community Edition example** at `examples/complete/community-edition/`, rendered
  by the new [Community Edition guide](docs/guides/community-edition.md): from one prepared
  host to a running instance with an NFS-backed volume attached, in one apply. Validated end to
  end on a Community Edition 2026.4 lab.
- `pcd_blockstorage_volume_type` and `pcd_cluster_blueprint` explain how `volume_backend_name`,
  `storage_backends_json`, `image_library_storage`, and `pcd_host_cluster_role.backends` fit
  together; the README's PCD-native table adds `pcd_cluster` and `pcd_host_cluster_role`.
- **Corrected `pcd_host_cluster_role.backends`:** it lists the *second-level* keys of
  `storage_backends_json` (the driver configuration names), not the top-level backend names as
  the description said. The top-level key is what becomes `volume_backend_name` on the host.
  Naming a top-level key in `backends` yields an empty backend set, `cinder-volume` cannot
  start, and the host is stuck converging while resmgr refuses every role change (409). The
  mistake was invisible while every example used the same name at both levels.

## [0.1.10] - 2026-09-03

### Changed

- **`pcd_cluster_blueprint`: `terraform destroy` now deletes the blueprint from PCD** (PCD-9783).
  Destroy used to be a no-op that only dropped the resource from state, so Terraform reported the
  blueprint destroyed while it lived on in the region. It now issues
  `DELETE /resmgr/v2/blueprint/<name>`; a blueprint that is already gone is success, and any other
  refusal fails the destroy instead of being hidden. Destroy whatever depends on the blueprint first
  (a `pcd_host_config` referencing it through `cluster_name`, and the clusters and host roles built
  on it). To stop managing an imported blueprint without deleting it, use `terraform state rm`.

### Security

- Bumped the indirect `google.golang.org/grpc` dependency to 1.83.1 (GHSA-vp52-pcj8-j9qc: heap
  memory exhaustion via HTTP/2 DATA frame fragmentation). As with the previous gRPC advisory, the
  provider's gRPC server only ever serves the local Terraform CLI over a private channel, so
  exposure was minimal.

## [0.1.9] - 2026-08-18

### Fixed

- `pcd_host_config_assignment`, `pcd_host_cluster_role` and `pcd_host_role` no longer disappear from
  state while a host is being deauthorised. resmgr answers the per-host endpoints with `404` for
  minutes after a host's last role is removed, while `GET /resmgr/v2/hosts` keeps reporting the host,
  its roles and its `hostconfig_id` throughout; the reads believed the `404` and removed resources
  that still existed, and the next apply then failed against the reality they never left — `409
  HostToHostconfigConflict` re-creating an assignment, `403 HostInAuthState` re-adding a role. A
  `404` is now checked against the host list before anything leaves state, and an unreadable list is
  an error rather than an absence. An ordinary read still costs one request.

### Security

- Bumped the indirect `google.golang.org/grpc` dependency to 1.82.1 (GHSA: gRPC-Go xDS RBAC and
  HTTP/2 vulnerabilities). The provider's gRPC server only ever serves the local Terraform CLI over
  a private channel and does not use xDS, so exposure was minimal.

## [0.1.8] - 2026-08-18

### Changed

- `pcd_host_config`: destroying one is now refused while any host is still assigned to it, and the
  check is fail-closed — if resmgr will not answer, the delete does not proceed. PCD accepts that
  delete, keeps the assignment, and from then on refuses to remove it (404) and refuses every
  re-assignment (409 `HostToHostconfigConflict`); deleting the host record does not clear it and the
  id cannot be re-created, so the host can never be assigned a host configuration — never onboarded —
  again. Remove the `pcd_host_config_assignment` first. The guard will be lifted once resmgr refuses
  the unsafe delete itself.
- `pcd_host_config_assignment`: destroying one now confirms the host has actually stopped reporting
  the host configuration instead of trusting the `204`, which resmgr returns whether or not it
  unbound anything. A binding Terraform believed was gone is what left a host strandable.

## [0.1.7] - 2026-08-18

### Fixed

- `pcd_cluster`, `pcd_cluster_blueprint`, `pcd_host_config` and the host reads behind
  `pcd_host_config_assignment` / `pcd_host_role`: an object resmgr no longer has is now removed from
  state. resmgr answers `GET` for a deleted cluster with `200` and a body of `null` rather than a
  `404`; that decoded into a zero-value struct with no error, so Read reported the resource as
  present-but-blank and never called `RemoveResource` — leaving Terraform convinced a destroyed
  region still existed and unable to rebuild it. A 200 that describes no object is now absence.
- `pcd_compute_instance`: `availability_zone = "<az>:<host>"` (admin host pin) no longer fails with "inconsistent result after apply" — the pin is preserved on read, as upstream does.

### Added
- `pcd_compute_instance`: `scheduler_hints` block (`group`, `different_host`, `same_host`,
  `additional_properties`) — upstream parity; makes `pcd_compute_servergroup` usable for
  affinity / anti-affinity placement.
- **`pcd_compute_instance` gains `block_device`** — Nova `block_device_mapping_v2`, mirroring
  `openstack_compute_instance_v2` so configurations port unchanged. This unlocks every boot
  source the PCD UI's Deploy VM wizard offers beyond "Image": boot from a **new volume**
  (`source_type = "image"`, `destination_type = "volume"`, `volume_size`, `volume_type`,
  `delete_on_termination` — the wizard's default), an **existing volume**, a **volume
  snapshot**, and **install from ISO** (a blank root volume at `boot_index = 0` plus the ISO
  as a `device_type = "cdrom"` volume at `boot_index = 1`). `image_id`/`image_name` become
  optional when a `block_device` with `boot_index = 0` supplies the root disk. Extra data disks
  at boot are `boot_index = -1`. Create-only, like upstream; use `pcd_compute_volume_attach`
  for day-2 attach/detach. When block devices are present the create call negotiates compute
  API microversion 2.67 (required for `volume_type` in a block-device mapping; PCD 2026.4
  serves up to 2.100); every other call keeps the provider's default so read paths are
  unchanged. Verified live against a 2026.4 CE: all four boot sources reach ACTIVE, the ISO
  path presents the installer as an IDE `cdrom` device with the blank target on virtio.
- **`pcd_compute_instance` gains `migration_priority`** — how PCD's Dynamic Resource
  Rebalancing (DRR) service treats the VM: `normal`, `low`, `high`, or `never` (excluded).
  Stored as the `migration-priority` server-metadata key, exactly as the PCD UI's "Set
  Migration Priority" dialog does; updatable in place, `""` clears. The key is reserved and
  kept out of `metadata` on read, so the two attributes never drift against each other, and
  configuring it directly in `metadata` is rejected.
- **`pcd_networking_network` gains `port_security_enabled`** (default `true`), mirroring
  `openstack_networking_network_v2`. Setting it `false` is what makes a Layer 2 / "Simple"
  network (the PCD UI's Simple Networking option: no subnet, no DHCP, no security groups —
  VMs manage their own addressing). Together with `segments` and the `simple_network` tag the
  UI keys on, an L2 network is now fully expressible in one resource. Note that Nova refuses
  to boot on a subnet-less network by network id ("requires a subnet in order to boot
  instances on"): attach the instance through a `pcd_networking_port` on the network instead —
  the L2 model anyway. The example shows both halves. Also read back by the
  `pcd_networking_network` data source.

## [0.1.6] - 2026-08-15

### Fixed
- **`pcd_cluster_blueprint` silently accepted `vm_high_availability` and
  `auto_resource_rebalancing`.** These are cluster-scoped settings: the blueprint API does
  not store them (a POST carrying them returns an object without either key), and the PCD
  UI never sends them. A user who set them on the blueprint believed HA/DRR were enabled
  when nothing had happened. Both attributes are removed; they live on `pcd_cluster`, where
  they take effect. Not a breaking change for configurations that omitted them.
- **`networking_type` and `enable_distributed_routing` are now read-only.** No product
  surface exposes them (the PCD UI hardcodes `ovn`/`true`; `pcdctl` has no blueprint
  capability), yet the API requires both on create with no server default. The provider now
  supplies the product values itself and rejects attempts to configure them, so a Terraform
  user cannot put a region into a state the UI would never produce.

### Added
- **`pcd_cluster_blueprint.vnc_floating_ip`** (and on the data source): the floating IP
  through which VM VNC consoles are reached. Set `""` to clear. Works around a resmgr
  quirk where `POST /v2/blueprint` silently discards `vncFloatingIp` and only `PUT`
  persists it — on create the provider follows the POST with a PUT when the value is set.

### Changed
- `instance_shared_storage` documentation now matches the UI toggle it maps to ("Enable
  if this path is mounted as shared storage (e.g. NFS) across all hosts") and references
  `vm_storage`, so the flag is discoverable next to the path it qualifies.

## [0.1.5] - 2026-08-15

### Fixed
- **`pcd_cluster` failed with "inconsistent result after apply" whenever
  `auto_resource_rebalancing` was set with a `rebalancing_strategy`, and a partial block such as
  `{ enabled = false }` persisted `""`/`0` on the server.** resmgr does no server-side
  normalization: it stores exactly what it is sent and applies its defaults only to absent
  keys, and the request marshalled Go zero values for every leaf the user did not configure.
  Unconfigured optional leaves are now omitted from the request so the server applies its
  own defaults, and read-back keeps configured values while adopting server values only for
  leaves the config left unset. All three shapes — partial, full, and omitted — now apply
  cleanly and plan with no changes, including after a forced refresh and an in-place update.

## [0.1.4] - 2026-08-14

### Fixed
- **`pcd_host_role` could not assign a role at all.** Create and Delete issued
  `PUT`/`DELETE /resmgr/v2/hosts/<id>/roles/<name>`, but resmgr exposes no writable roles
  sub-resource on v2 and answers `404 RoleNotFound`; role assignment lives only on v1. Every
  `pcd_host_role` apply failed against PCD 2026.4. The resource now uses a v1 client.
  Blueprints and host configs are unaffected — they exist only on v2 (`/resmgr/v1/blueprint`
  and `/resmgr/v1/hostconfigs` both 404) and continue to use it.
- **`pcd_host_role` reported permanent drift**, which would have persisted even once the
  write path was fixed. Read compared the configured role name against `GET /v2/hosts/<id>`,
  whose `roles` are mapped "uber-roles" (`hypervisor`) rather than the granular `pf9-*` names
  a role is assigned by, so the match never succeeded and Terraform removed the resource from
  state and recreated it on every plan. Read now uses v1, which reports granular names.
- **`pcd_cluster_blueprint` showed a `storage_backends_json` diff on every plan.** resmgr
  echoes the blob with its own spacing and in insertion order, while `jsonencode()` emits
  compact output with sorted keys — semantically identical, textually different, so Terraform
  reported an in-place update that never converged. The read-back is now canonicalised
  (compact, keys sorted) in both the resource and the data source.

### Fixed (found by one-shot region bring-up validation)
- **`pcd_host_cluster_role.wait_until_converged` could return early during onboarding.**
  `role_status` aggregates only the roles assigned at that moment, so while several cluster
  roles were being assigned concurrently there was a window where it read `ok` before the
  others landed — un-gating downstream resources (an image upload against a Glance that was
  not serving yet). The wait now also requires the cluster role's own granular marker
  (e.g. `pf9-glance-role` for `image-library`) to report applied.
- **`pcd_cluster` creation failed on freshly deployed regions.** resmgr answers
  `500 Request Failed` to `POST /v2/clusters` until the compute control plane is warm
  (the PCD UI health-checks Nova before offering the dialog); the identical request
  succeeds minutes later. Create now retries 500s for a bounded window so a single apply
  can bring up a region from nothing.

### Added
- **New resource `pcd_host_cluster_role`** — assigns PCD *cluster roles* (`hypervisor`,
  `image-library`, `persistent-storage`, `dns`) via the resmgr v2 uber-role API, the same
  call the PCD UI onboards hosts with. The control plane expands a cluster role into its
  granular `pf9-*` roles and computes their settings from the cluster blueprint and the
  host's host configuration (`persistent-storage` takes a `backends` list naming entries in
  the blueprint's `storage_backends_json`; `hypervisor` takes `host_cluster`, which PCD
  2026.4 requires). An optional `wait_until_converged` blocks until the host reports
  `role_status = ok` — tolerating the transient `failed` flaps normal onboarding produces —
  so a single configuration can onboard a hypervisor and boot instances on it in one apply.
  Assignment and removal retry through resmgr's transient `409 RoleUpdateConflict` while a
  host is converging. This closes the gap that made a fresh region impossible to bring up
  with Terraform alone: `pcd_host_role` applies granular roles with *default* settings,
  which wedges the host on settings-bearing roles (see its documentation for when it is
  still appropriate).
- **New resource `pcd_cluster`** — manages PCD clusters (host clusters / host groups), the
  unit hypervisors join and the scope for VM high-availability, auto-rebalancing, GPU, and
  CPU-model settings. Required by `pcd_host_cluster_role`'s `hypervisor` role, whose
  `host_cluster` names it.
- `Config.ResmgrV1Client()` alongside `ResmgrV2Client()`. An `endpoint_overrides` entry for
  `resmgr` now names the service rather than one of its API versions: the required version is
  applied to it, replacing any version the override already carries, so a single override
  serves both clients.
- **`pcd_networking_network` gains `segments`** — provider-network attributes (admin only),
  mirroring `openstack_networking_network_v2`. A single segment creates a physical network
  (`network_type` `flat`/`vlan` on a `physical_network` label, optional `segmentation_id`),
  sent as top-level `provider:*` attributes; multiple segments use Neutron's multi-provider
  `segments` form. Create-only and not refreshed from the API, matching the upstream
  provider's behavior. Without this, provider networks — including any external network —
  could not be created by Terraform at all.

## [0.1.3] - 2026-08-14

### Changed
- Drop the stale "pre-release, not yet published to the Terraform Registry" status note from
  the README — the provider has been published at
  [`platform9/pcd`](https://registry.terraform.io/providers/platform9/pcd) since v0.1.0.
  Docs-only; no provider behavior change.

## [0.1.2] - 2026-08-11

### Changed
- Render the provider name as **PCD** (not `pcd`) in generated documentation titles — the
  overview page heading is now "PCD Provider" and each resource/data-source page title reads
  "… - PCD". Done via `tfplugindocs --rendered-provider-name PCD` (wired into `make generate`
  and the CI docs job). Resource/data-source *type* names (`pcd_*`) are unchanged, as is the
  provider's registry address `platform9/pcd`. Docs-only; no provider behavior change.

## [0.1.1] - 2026-08-11

### Changed
- Commit the generated registry documentation (`docs/`) so the Terraform Registry renders the
  provider's resource, data-source, and guide pages. v0.1.0 shipped without a committed `docs/`
  tree — the Registry builds documentation from the repository at the release tag, so its
  "Documentation" tab was empty. The docs are now generated with `tfplugindocs` (`make generate`)
  from the schema descriptions, `examples/`, and `templates/`, and committed. No provider
  behavior change.

## [0.1.0] - 2026-08-07

Initial public release: a first-party Terraform provider for Platform9 Private Cloud
Director, covering the OpenStack services PCD exposes plus PCD-native cluster/host
management (`resmgr`) that has no OpenStack-provider equivalent.

### Added
- Initial provider scaffold (`terraform-plugin-framework`, protocol 6), module
  `github.com/platform9/terraform-provider-pcd`, registry address `platform9/pcd`.
- Provider configuration schema with `OS_*` environment fallbacks: password, token, and
  application-credential auth; self-signed TLS support (`insecure`, `cacert_file`,
  `cert`/`key`); `region`, `endpoint_overrides`, and Keystone v3 domain/project scoping.
- gophercloud v2 client wiring (`internal/clients`) with a shared, authenticated
  `Config` handed to every resource and data source.
- Data source `pcd_identity_auth_scope` (ported from
  `openstack_identity_auth_scope_v3`) — reports the current token's user, project,
  domain, and roles.
- Verified CE 2026.4 compatibility from Step 0 preflight.
- Acceptance test harness (`internal/acctest`: protocol-6 provider factory + `PreCheck`)
  and the first acceptance test for `pcd_identity_auth_scope` (passes against the CE lab).
- `test.yml` CI: build, vet, gofmt, unit tests, and `terraform fmt` on examples.
- Identity (Keystone v3) resources: `pcd_identity_project`, `pcd_identity_role`,
  `pcd_identity_user`, `pcd_identity_role_assignment`, `pcd_identity_application_credential`.
- Identity data sources: `pcd_identity_project`, `pcd_identity_user`, `pcd_identity_role`.
- Identity groups (close api-docs coverage): `pcd_identity_group` resource + data source, and
  `pcd_identity_group_membership` (one user↔group pair per resource, mapping to
  `PUT/DELETE /groups/{id}/users/{user_id}`).
- Images (Glance v2): `pcd_images_image` resource (local-file upload + web-download import,
  status waiter, checksum verify, unprotect-before-delete, settable custom `properties`
  metadata) and `pcd_images_image` / `pcd_images_image_ids` data sources.
- Networking (Neutron v2): resources `pcd_networking_network`, `_subnet`, `_secgroup`,
  `_secgroup_rule`, `_router`, `_router_interface`; data sources `pcd_networking_network`,
  `_subnet`, `_secgroup`.
- Networking extras: `pcd_networking_port` (fixed IPs, security groups, allowed-address
  pairs, tags) and `pcd_networking_floatingip` (allocate from an external network by
  `pool` name, associate/disassociate to a port); data sources `pcd_networking_port`,
  `_port_ids`, `_router`, `_subnet_ids`, and `_floatingip`. Ports and floating IPs are
  code-complete with acceptance tests.
- Networking route and association resources: `pcd_networking_router_route` and
  `pcd_networking_subnet_route` (manage a single static/host route without disturbing
  others, serialized per parent to avoid clobbering); `pcd_networking_port_secgroup_associate`
  (attach security groups to an unmanaged port, shared or exclusive via `enforce`); and
  `pcd_networking_floatingip_associate` (bind a pre-allocated floating IP to a port).
- Compute (Nova v2): resources `pcd_compute_keypair`, `pcd_compute_flavor`,
  `pcd_compute_servergroup`, `pcd_compute_instance` (boot, in-place resize, import); data
  sources `pcd_compute_flavor`, `pcd_compute_keypair`, `pcd_compute_availability_zones`.
  The instance resource reads back all server-computed fields (availability zone,
  security groups, network) after apply, and only pushes metadata when the user manages it.
- Compute follow-ups: `pcd_compute_flavor` gains settable `extra_specs` (added/changed/
  removed in place; the flavor's other attributes are now correctly immutable);
  `pcd_compute_instance` supports in-place **resize** on a flavor change and booting by
  `image_name` (resolved via Glance, alternative to `image_id`); new resources
  `pcd_compute_interface_attach` (attach a port/network to a server) and
  `pcd_compute_volume_attach` (attach a Cinder volume to a server).
- Block storage (Cinder v3): `pcd_blockstorage_volume` resource (create/extend/import;
  code-complete — acceptance is blocked on the CE lab having no storage backend) and
  `pcd_blockstorage_volume` / `pcd_blockstorage_snapshot` data sources.
- Block storage gap resources (close api-docs coverage): `pcd_blockstorage_volume_type`
  (name/description/`is_public`/`extra_specs`, with in-place spec add/change/remove via the
  extra-specs sub-API — needs no storage backend), `pcd_blockstorage_snapshot` (was
  data-source-only; now a managed resource with async wait-for-`available`), and
  `pcd_blockstorage_volume_backup` (backup/restore lifecycle, async waiter).
- Load balancing (Octavia v2) — Phase 3: `pcd_lb_loadbalancer`, `pcd_lb_listener`,
  `pcd_lb_pool`, `pcd_lb_member`, `pcd_lb_monitor` resources and a `pcd_lb_loadbalancer`
  data source. Every child operation resolves the root load balancer and waits for its
  `provisioning_status` to return to `ACTIVE` before and after mutating (Octavia serializes
  changes per load balancer). PCD ships the **OVN** provider only, which is L4
  (TCP/UDP/SCTP); use L4 listener protocols and OVN-supported pool algorithms. L7
  policy/rule resources are omitted because the OVN provider does not support L7.
  `pcd_lb_loadbalancer` exposes `loadbalancer_provider` (defaults to `ovn`) — required
  because Octavia's server-side default provider is `amphora`, which PCD does not enable.
- DNS (Designate v2) — Phase 3: `pcd_dns_zone` and `pcd_dns_recordset` resources plus a
  `pcd_dns_zone` data source. Zone and recordset create/update/delete are asynchronous,
  so applies wait for the object to reach `ACTIVE` (and to disappear after delete).
- Key management (Barbican v1) — Phase 3: `pcd_keymanager_secret` (write-only, sensitive
  `payload`) and `pcd_keymanager_container` (grouped secrets) resources plus a
  `pcd_keymanager_secret` data source (optionally fetches the payload). Barbican identifies
  objects by URL refs; the resources expose the full ref and use the bare UUID as the ID.
- Network QoS (Neutron `qos` extension) — Phase 3: `pcd_networking_qos_policy` and its three
  rule types — `pcd_networking_qos_bandwidth_limit_rule`, `pcd_networking_qos_dscp_marking_rule`,
  `pcd_networking_qos_minimum_bandwidth_rule` — plus a `pcd_networking_qos_policy` data source.
  Rules are nested under a policy and imported by a composite `<qos_policy_id>/<rule_id>` ID.
- Project quotas — Phase 3: `pcd_compute_quotaset` (Nova), `pcd_networking_quota` (Neutron), and
  `pcd_blockstorage_quotaset` (Cinder). Each manages the per-project quota limits for its service;
  only the fields you set are managed (omitted fields keep their server value), and destroying the
  resource stops managing the quotas without resetting them to defaults (matching the upstream
  provider). Imported by a composite `<project_id>/<region>` ID (legacy bare `<project_id>` is
  also accepted). Cinder per-volume-type quotas (`volume_type_quota`) are not yet implemented.

- Cluster blueprint / host management (PCD `resmgr` API — the first non-OpenStack, non-gophercloud
  service): a thin `resmgr` v2 REST client (`clients.Config.ResmgrV2Client()`, endpoint resolved
  from the Keystone catalog, token via the shared ProviderClient) plus `pcd_host_config` (interface
  ↔ traffic-type mapping and physical-network labels), `pcd_host_role` (assign a role such as
  `pf9-ostackhost-neutron` to a host), `pcd_host_config_assignment` (attach a host config to a host),
  and a `pcd_cluster_blueprint` data source (read a blueprint by name).
- `pcd_cluster_blueprint` resource — manage a cluster blueprint (networking, image library, VM
  storage, HA/rebalancing, and Cinder backends). PCD supports one blueprint per region, so the
  usual workflow is to `terraform import` the existing blueprint and manage it in place (in-place
  update verified live). The write API requires the whole object, so all attributes are
  `Optional+Computed` and round-tripped; `storage_backends_json` is sensitive (driver credentials)
  and is read back so writes preserve the current backends unless you change it.
- Registry documentation generation wired via `tfplugindocs` (`make generate`) — renders
  `docs/` for every resource and data source plus the provider index from schema
  descriptions. Generated docs are produced on demand / at release and are not committed.
- CI: `golangci-lint` (v2) and a docs-generation smoke test added to `test.yml`.
- Documentation examples and guides: a self-contained Terraform `examples/` snippet for
  every resource and data source (with `import.sh` for importable resources), rendered as
  the "Example Usage" and "Import" sections; `templates/` add a **subcategory** to each
  page so the registry groups resources by service (Identity, Images, Networking, Compute,
  Block Storage); and two guides — **Authentication** and **Migrating from
  terraform-provider-openstack** (authored in `templates/guides/`).

- Provider `cloud` (clouds.yaml) support: when `cloud` (or `OS_CLOUD`) is set, auth
  defaults are sourced from a `clouds.yaml` entry (searched at `$OS_CLIENT_CONFIG_FILE`,
  `./clouds.yaml`, `~/.config/openstack/clouds.yaml`, `/etc/openstack/clouds.yaml`).
  Precedence is explicit config > `OS_*` env > `clouds.yaml`.

### Known gaps
- `max_retries` / retry transport and per-resource `region` override are stubs pending
  Phase 1.
