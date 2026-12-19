package main

import plugins "github.com/goharbormaster/harbormaster/pkg/plugins"

// Connection fields: credentials for the KubeVirt cluster.
// Rendered in the deploy dialog; values arrive in PluginConfig.Conn.
var ConnectionSchema = []plugins.ConnFieldSchema{
	{
		Key:         "kubeconfig",
		Label:       "Kubeconfig",
		Type:        "password",
		Placeholder: "apiVersion: v1\nkind: Config\n...",
		Hint:        "Contents of a kubeconfig with access to the cluster running KubeVirt (usually ~/.kube/config). Stored on the cluster record and redacted in API responses.",
		Required:    true,
	},
	{
		Key:     "namespace",
		Label:   "Namespace",
		Type:    "text",
		Default: "default",
		Hint:    "Namespace where the VirtualMachine objects and disks are created.",
	},
}

// Additional fields: per-deployment knobs (not credentials).
// Values arrive in PluginConfig.Additional.
var AdditionalSchema = []plugins.AdditionalFieldSchema{
	{
		ConnFieldSchema: plugins.ConnFieldSchema{
			Key:     "image",
			Label:   "Root disk image",
			Type:    "text",
			Default: defaultRootImage,
			Hint:    "Containerdisk image for the node's root disk, used when the deployment does not override the template.",
		},
	},
	{
		ConnFieldSchema: plugins.ConnFieldSchema{
			Key:   "storageClass",
			Label: "Storage class",
			Type:  "text",
			Hint:  "Storage class for additional node disks. Empty uses the cluster's default storage class.",
		},
	},
	{
		ConnFieldSchema: plugins.ConnFieldSchema{
			Key:   "cloudInitUserData",
			Label: "Cloud-init user data",
			Type:  "password",
			Hint:  "Optional cloud-init user-data injected into every VM (for example, installing the operator's SSH key). Empty disables the cloud-init disk.",
		},
	},
}

// Settings fields: operator-editable server-wide values, rendered in
// Settings → Drydocks and delivered at Init as PluginConfig.Settings.
var SettingsSchema = []plugins.SettingsFieldSchema{
	{
		Key:         "operationTimeoutSeconds",
		Label:       "Operation timeout (seconds)",
		Type:        "number",
		Default:     "600",
		Description: "How long to wait for a VM IP or power transition.",
		Hint:        "Whole seconds. Applied as the context timeout of each VM operation.",
	},
	{
		Key:         "pollIntervalSeconds",
		Label:       "Poll interval (seconds)",
		Type:        "number",
		Default:     "5",
		Description: "Interval between VM state polls while waiting for an IP.",
		Hint:        "Whole seconds between polls of the VirtualMachineInstance status.",
	},
}

// Per-node fields: rendered per disk in the deploy form and the Add
// Node dialog. Values arrive in Disk.DiskConfig by key.
var PerNodeSchema = []plugins.PerNodeFieldSchema{
	{
		ConnFieldSchema: plugins.ConnFieldSchema{
			Key:     "diskBus",
			Label:   "Disk bus",
			Type:    "select",
			Default: "virtio",
			Hint:    "KubeVirt disk bus for this disk (virtio is the fast paravirtualized default).",
		},
		Options: []string{"virtio", "scsi", "sata"},
		Target:  plugins.PerNodeTargetDisk,
	},
}
