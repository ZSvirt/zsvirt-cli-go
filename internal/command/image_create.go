package command

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type imageCreateSpec struct {
	Name         string   `yaml:"name"`
	URL          string   `yaml:"url"`
	Storages     []string `yaml:"imageStorageName"`
	Description  *string  `yaml:"description"`
	MediaType    string   `yaml:"mediaType"`
	Format       string   `yaml:"format"`
	GuestOS      string   `yaml:"guestOsType"`
	Platform     string   `yaml:"platform"`
	Architecture string   `yaml:"architecture"`
	System       bool     `yaml:"system"`
	Virtio       bool     `yaml:"virtio"`
	ID           string   `yaml:"resourceUuid"`
	Tags         []string `yaml:"tagUuids"`
	SystemTags   []string `yaml:"systemTags"`
	UserTags     []string `yaml:"userTags"`
}

func (o *options) createImageCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "image [name]", Short: "Import an image into explicit backup storage", Args: cobra.MaximumNArgs(1)}
	flags := cmd.Flags()
	var input imageCreateSpec
	var description string
	file := flags.StringP("file", "f", "", "YAML or JSON image specification")
	flags.StringVar(&input.URL, "url", "", "Image source URL or server-local path")
	flags.StringSliceVar(&input.Storages, "image-storage", nil, "Backup storage names or UUIDs")
	flags.StringVarP(&description, "description", "d", "", "Image description")
	flags.StringVar(&input.MediaType, "media-type", "RootVolumeTemplate", "Image media type")
	flags.StringVar(&input.Format, "format", "qcow2", "Image format")
	flags.StringVar(&input.GuestOS, "guest-os-type", "", "Guest operating system type")
	flags.StringVar(&input.Platform, "platform", "", "Image platform")
	flags.StringVar(&input.Architecture, "architecture", "x86_64", "Image architecture")
	flags.BoolVar(&input.System, "system", false, "Import a system image")
	flags.BoolVar(&input.Virtio, "virtio", false, "Set VirtIO support")
	flags.StringVar(&input.ID, "resource-uuid", "", "New image UUID (generated when omitted)")
	flags.StringSliceVar(&input.Tags, "tag", nil, "Existing tag UUIDs")
	flags.StringSliceVar(&input.SystemTags, "system-tag", nil, "System tags")
	flags.StringSliceVar(&input.UserTags, "user-tag", nil, "User tags")
	exact := flags.Bool("uuid-only", false, "Require UUIDs for backup storage selectors")
	yes := flags.BoolP("yes", "y", false, "Confirm the image import")
	preview := flags.Bool("dry-run", false, "Check the image and backup storage scope without importing")
	timeout := flags.Duration("request-timeout", 30*time.Minute, "Deadline for lookup, import and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || flags.Changed("file") && *file == "" {
			return output.Failure(output.Usage, "Specify a valid file path and positive timeout.")
		}
		if err := o.requireConfirmation(cmd, "image import", *preview, *yes); err != nil {
			return err
		}
		var spec imageCreateSpec
		if *file != "" {
			var err error
			spec, err = readImageCreateFile(*file)
			if err != nil {
				return err
			}
		}
		if len(args) != 0 {
			spec.Name = args[0]
		}
		for _, item := range []struct {
			flag, value string
			field       *string
		}{
			{"url", input.URL, &spec.URL}, {"media-type", input.MediaType, &spec.MediaType}, {"format", input.Format, &spec.Format},
			{"guest-os-type", input.GuestOS, &spec.GuestOS}, {"platform", input.Platform, &spec.Platform},
			{"architecture", input.Architecture, &spec.Architecture}, {"resource-uuid", input.ID, &spec.ID},
		} {
			if flags.Changed(item.flag) {
				*item.field = item.value
			}
		}
		if flags.Changed("description") {
			spec.Description = &description
		}
		if flags.Changed("image-storage") {
			spec.Storages = input.Storages
		}
		if flags.Changed("tag") {
			spec.Tags = input.Tags
		}
		if flags.Changed("system-tag") {
			spec.SystemTags = input.SystemTags
		}
		if flags.Changed("user-tag") {
			spec.UserTags = input.UserTags
		}
		if flags.Changed("virtio") {
			spec.Virtio = input.Virtio
		}
		if flags.Changed("system") {
			spec.System = input.System
		}
		if spec.MediaType == "" {
			spec.MediaType = "RootVolumeTemplate"
		}
		if spec.Format == "" {
			spec.Format = "qcow2"
		}
		if spec.MediaType == "ISO" {
			spec.Format = "iso"
		}
		if spec.Architecture == "" {
			spec.Architecture = "x86_64"
		}
		if spec.ID == "" && !flags.Changed("resource-uuid") {
			var err error
			spec.ID, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		target, err := validateImageCreate(spec)
		if err != nil {
			return err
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
		if err := requireUnusedResource(ctx, cli, management.Images, spec.ID); err != nil {
			return err
		}
		storage, err := resolveImageStorages(ctx, cli, spec.Storages, *exact, true)
		if err != nil {
			return err
		}
		target["backupStorageUuids"] = storage
		result := serviceActionResult{Operation: "create", Kind: "image", UUID: spec.ID, Status: "skipped", Target: target}
		if *preview {
			return o.printServiceAction(cmd, result)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Import", contextName, "image "+spec.ID+" on backup storage "+strings.Join(storage, ", "), *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceAction(cmd, result)
		}
		change := management.ImageChange{Storage: storage, Create: param.AddImageParam{
			BaseParam: param.BaseParam{SystemTags: spec.SystemTags, UserTags: spec.UserTags},
			Params: param.AddImageParamDetail{Name: spec.Name, ResourceUuid: &spec.ID, Url: spec.URL,
				BackupStorageUuids: storage, MediaType: &spec.MediaType, Format: &spec.Format, Architecture: &spec.Architecture,
				Description: spec.Description, GuestOsType: pointerIfSet(spec.GuestOS), Platform: pointerIfSet(spec.Platform),
				System: spec.System, Virtio: &spec.Virtio, TagUuids: spec.Tags},
		}}
		outcome, err := cli.ChangeImage(ctx, "create", spec.ID, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := verifyImageImport(ctx, cli, spec.ID, target, storage)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", observed
		return o.printServiceAction(cmd, result)
	}
	return cmd
}

func readImageCreateFile(path string) (imageCreateSpec, error) {
	var document struct {
		imageCreateSpec `yaml:",inline"`
		Kind            string           `yaml:"kind"`
		APIVersion      string           `yaml:"apiVersion"`
		Spec            *imageCreateSpec `yaml:"spec"`
		Metadata        struct {
			Name        string            `yaml:"name"`
			Description *string           `yaml:"description"`
			ID          string            `yaml:"uuid"`
			Tags        []string          `yaml:"tags"`
			Labels      map[string]string `yaml:"labels"`
		} `yaml:"metadata"`
	}
	if err := readStorageSpec(path, &document); err != nil {
		return imageCreateSpec{}, err
	}
	if document.Kind != "" && document.Kind != "Image" {
		return imageCreateSpec{}, output.Failure(output.Usage, "Expected an Image document.")
	}
	if document.Spec == nil {
		return document.imageCreateSpec, nil
	}
	spec := *document.Spec
	if spec.ID == "" {
		spec.ID = document.Metadata.ID
	}
	if spec.Name == "" {
		spec.Name = document.Metadata.Name
	}
	if spec.Description == nil {
		spec.Description = document.Metadata.Description
	}
	if spec.Tags == nil {
		spec.Tags = document.Metadata.Tags
	}
	return spec, nil
}

func validateImageCreate(spec imageCreateSpec) (management.Inventory, error) {
	if strings.TrimSpace(spec.Name) == "" || !management.IsUUID(spec.ID) || len(spec.Storages) == 0 || !usableImageSource(spec.URL) {
		return nil, output.Failure(output.Usage, "Specify a name, new image UUID, supported source and at least one backup storage.")
	}
	for _, id := range spec.Tags {
		if !management.IsUUID(id) {
			return nil, output.Failure(output.Usage, "Use exact UUIDs for existing tags.")
		}
	}
	target := management.Inventory{"name": spec.Name, "mediaType": spec.MediaType, "architecture": spec.Architecture,
		"system": spec.System, "virtio": spec.Virtio}
	if spec.Platform != "" {
		target["platform"] = spec.Platform
	}
	if !validImageMetadata(target) || spec.System && spec.Format == "iso" {
		return nil, output.Failure(output.Usage, "Choose supported image metadata. System images require a volume template.")
	}
	if spec.Description != nil {
		target["description"] = *spec.Description
	}
	if spec.GuestOS != "" {
		target["guestOsType"] = spec.GuestOS
	}
	target["format"] = spec.Format
	return target, nil
}

func usableImageSource(raw string) bool {
	if strings.HasPrefix(raw, "/") {
		return len(raw) > 1 && !strings.ContainsAny(raw, "\r\n\x00")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https", "ftp", "sftp":
		return u.Hostname() != ""
	case "file":
		return u.Host == "" && strings.HasPrefix(u.Path, "/")
	default:
		return false
	}
}

func verifyImageImport(ctx context.Context, cli *management.InventoryClient, id string, target management.Inventory, storage []string) (management.Inventory, error) {
	image, err := cli.Get(ctx, management.Images, id)
	if err != nil {
		return nil, err
	}
	copies, err := readImageReplicaStates(image)
	if err != nil {
		return nil, err
	}
	properties := management.Inventory{}
	for key, value := range target {
		if key != "backupStorageUuids" {
			properties[key] = value
		}
	}
	if len(copies) == 0 || len(storage) != 0 && len(storage) != len(copies) ||
		image.Text("status") != "Ready" || !offeringMatches(image, properties) {
		return nil, output.Failure(output.Conflict, "Image import did not produce the requested metadata and storage inventory.")
	}
	for _, id := range storage {
		if copies[id] != "Ready" {
			return nil, output.Failure(output.Conflict, "A selected backup storage omitted its Ready image copy.")
		}
	}
	for _, status := range copies {
		if status != "Ready" {
			return nil, output.Failure(output.Conflict, "An image backup storage copy is not Ready.")
		}
	}
	return projectImageAction(image, copies), nil
}
