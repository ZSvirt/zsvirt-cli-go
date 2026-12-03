package command

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) addStorageCommand(target storageTarget, operation, kind string) *cobra.Command {
	cmd := &cobra.Command{Use: operation + " <name>", Short: "Add " + kind + " storage and verify its inventory", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	address := flags.String("url", "", "Storage path or NFS export")
	description := flags.StringP("description", "d", "", "Storage description")
	declaredType := flags.String("type", "", "Native storage type")
	idFlag := flags.String("resource-uuid", "", "New storage UUID (generated when omitted)")
	tags := flags.StringSlice("tag", nil, "Existing tag UUIDs")
	systemTags := flags.StringSlice("system-tag", nil, "System tags")
	userTags := flags.StringSlice("user-tag", nil, "User tags")
	flags.StringSlice("fields", nil, "Select storage or operation columns in table output")
	var zone, hostname, username, passwordFile *string
	var fromStdin, importImages *bool
	var sshPort *int
	if target.primary() {
		zone = flags.String("zone", "", "Zone name or UUID")
	} else {
		hostname = flags.String("hostname", "", "ImageStore host name or address")
		username = flags.String("username", "root", "ImageStore SSH user")
		passwordFile = flags.String("password-file", "", "Read the SSH password from a local file")
		fromStdin = flags.Bool("password-stdin", false, "Read the SSH password from standard input")
		sshPort = flags.Int("ssh-port", 22, "ImageStore SSH port")
		importImages = flags.Bool("import-images", false, "Import images already in the store")
	}
	exact := flags.Bool("uuid-only", false, "Require a Zone UUID")
	yes := flags.BoolP("yes", "y", false, "Confirm adding storage")
	preview := flags.Bool("dry-run", false, "Verify the storage scope without writing")
	timeout := flags.Duration("request-timeout", 15*time.Minute, "Deadline for lookup, provisioning and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := strings.Fields(target.fields)
		if !target.primary() {
			fields = append(fields, "importImages")
		}
		columns, err := o.actionColumns(cmd, fields)
		if err != nil {
			return err
		}
		name := args[0]
		if *timeout <= 0 || strings.TrimSpace(name) == "" || !validStorageAddress(kind, *address) {
			return output.Failure(output.Usage, "Specify a storage name, a valid --url and a positive timeout.")
		}
		if flags.Changed("type") && !strings.EqualFold(*declaredType, kind) {
			return output.Failure(output.Usage, "--type must match the native storage type selected by this command.")
		}
		for _, tag := range *tags {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact UUIDs for --tag.")
			}
		}
		if target.primary() && strings.TrimSpace(*zone) == "" {
			return output.Failure(output.Usage, "Primary storage requires --zone.")
		}
		if !target.primary() {
			if strings.TrimSpace(*hostname) == "" || strings.TrimSpace(*username) == "" || *sshPort < 1 || *sshPort > 65535 {
				return output.Failure(output.Usage, "Specify an ImageStore host, SSH user and valid port.")
			}
			if flags.Changed("password-file") && *passwordFile == "" || *passwordFile != "" && *fromStdin || *fromStdin && !*preview && !*yes {
				return output.Failure(output.Usage, "Use one password source. A write with --password-stdin requires --yes.")
			}
		}
		if err := o.requireConfirmation(cmd, operation, *preview, *yes); err != nil {
			return err
		}
		id := strings.ToLower(*idFlag)
		if flags.Changed("resource-uuid") && !management.IsUUID(id) {
			return output.Failure(output.Usage, "Specify a valid --resource-uuid.")
		}
		if id == "" {
			id, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		if err := requireUnusedResource(ctx, cli, target.resource, id); err != nil {
			return err
		}
		expected := management.Inventory{"name": name, "type": kind, "url": *address}
		scope := management.Inventory{"name": name, "type": kind}
		var zoneID string
		if target.primary() {
			row, err := cli.Resolve(ctx, management.Zones, *zone, *exact)
			if err != nil {
				return err
			}
			zoneID = row.Text("uuid")
			scope["zoneUuid"], expected["zoneUuid"] = zoneID, zoneID
		} else {
			scope["importImages"] = *importImages
		}
		var desc *string
		if flags.Changed("description") {
			desc, expected["description"] = description, *description
		}
		result := serviceActionResult{Operation: operation, Kind: target.kind, UUID: id, Status: "skipped", Target: scope}
		if *preview {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		label := target.kind + " " + id
		if zoneID != "" {
			label += " in Zone " + zoneID
		} else if *importImages {
			label += " and import existing images"
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Add", contextName, label, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		base := param.BaseParam{UserTags: *userTags, SystemTags: *systemTags}
		var change management.StorageAdd
		if target.primary() {
			detail := param.AddLocalPrimaryStorageParamDetail{Url: *address, Name: name, Description: desc,
				Type: &kind, ZoneUuid: zoneID, ResourceUuid: &id, TagUuids: *tags}
			change.LocalPrimary = param.AddLocalPrimaryStorageParam{BaseParam: base, Params: detail}
			change.NFS = param.AddNfsPrimaryStorageParam{BaseParam: base, Params: param.AddNfsPrimaryStorageParamDetail(detail)}
		} else {
			secret, err := readSSHPassword(cmd, *passwordFile, *fromStdin)
			if err != nil {
				return err
			}
			change.Image = param.AddImageStoreBackupStorageParam{BaseParam: base, Params: param.AddImageStoreBackupStorageParamDetail{
				Url: *address, Name: name, Description: desc, Type: &kind, ResourceUuid: &id, TagUuids: *tags,
				Hostname: *hostname, Username: *username, SshPort: sshPort, Password: secret, ImportImages: importImages,
			}}
		}
		outcome, err := cli.AddStorage(ctx, kind, id, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		row, err := cli.Get(ctx, target.resource, id)
		if err == nil && !offeringMatches(row, expected) {
			err = output.Failure(output.Conflict, "The storage inventory differs from the requested identity or settings.")
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", target.project(row)
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func validStorageAddress(kind, address string) bool {
	if address == "" || len(address) > 2048 || strings.TrimSpace(address) != address || strings.ContainsAny(address, "\r\n\x00") {
		return false
	}
	switch kind {
	case "LocalStorage":
		return strings.HasPrefix(address, "/")
	case "NFS":
		server, _, ok := strings.Cut(address, ":/")
		return ok && server != "" && !strings.ContainsAny(server, "/@ \t")
	default:
		return true
	}
}

func readSSHPassword(cmd *cobra.Command, file string, fromStdin bool) (*string, error) {
	reader := cmd.InOrStdin()
	if file != "" {
		handle, err := os.Open(file)
		if err != nil {
			return nil, output.Failure(output.Usage, "Could not read the SSH password file.")
		}
		defer handle.Close()
		reader = handle
	} else if !fromStdin {
		return nil, nil
	}
	secret, err := readSecret(reader)
	if file != "" {
		secret = strings.TrimSuffix(strings.TrimSuffix(secret, "\n"), "\r")
	}
	if err != nil || secret == "" {
		return nil, output.Failure(output.Usage, "Expected a nonempty UTF-8 SSH password.")
	}
	return &secret, nil
}
