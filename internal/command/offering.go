package command

import (
	"bytes"
	"context"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"gopkg.in/yaml.v3"
)

type offeringSpec struct {
	Name       string   `yaml:"name"`
	Note       *string  `yaml:"description"`
	DiskSize   string   `yaml:"diskSize"`
	CPU        int      `yaml:"cpuNum"`
	Memory     string   `yaml:"memorySize"`
	Reserved   string   `yaml:"reservedMemorySize"`
	Allocator  string   `yaml:"allocatorStrategy"`
	SortKey    *int     `yaml:"sortKey"`
	Type       string   `yaml:"type"`
	ID         string   `yaml:"resourceUuid"`
	Tags       []string `yaml:"tagUuids"`
	SystemTags []string `yaml:"systemTags"`
	UserTags   []string `yaml:"userTags"`
}

func readOfferingFile(path, kind string) (offeringSpec, error) {
	var document struct {
		offeringSpec `yaml:",inline"`
		Kind         string        `yaml:"kind"`
		APIVersion   string        `yaml:"apiVersion"`
		Spec         *offeringSpec `yaml:"spec"`
		Metadata     struct {
			Name        string            `yaml:"name"`
			Description *string           `yaml:"description"`
			ID          string            `yaml:"uuid"`
			Tags        []string          `yaml:"tags"`
			Labels      map[string]string `yaml:"labels"`
		} `yaml:"metadata"`
	}
	if err := readStorageSpec(path, &document); err != nil {
		return offeringSpec{}, err
	}
	if document.Kind != "" && document.Kind != kind {
		return offeringSpec{}, output.Failure(output.Usage, "The specification kind is different from the offering command.")
	}
	if document.Spec == nil {
		return document.offeringSpec, nil
	}
	spec := *document.Spec
	if spec.Name == "" {
		spec.Name = document.Metadata.Name
	}
	if spec.Note == nil {
		spec.Note = document.Metadata.Description
	}
	if spec.ID == "" {
		spec.ID = document.Metadata.ID
	}
	if spec.Tags == nil {
		spec.Tags = document.Metadata.Tags
	}
	return spec, nil
}

func readStorageSpec(path string, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return output.Failure(output.Usage, "Unable to read the selected specification.")
	}
	defer file.Close()
	const maxSpec = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(file, maxSpec+1))
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err != nil || len(data) > maxSpec || dec.Decode(target) != nil || dec.Decode(new(yaml.Node)) != io.EOF {
		return output.Failure(output.Usage, "Expected one YAML or JSON specification of at most 1 MiB.")
	}
	return nil
}

func (o *options) createOfferingCommand(kind, collection string) *cobra.Command {
	cmd := &cobra.Command{Use: kind + " [name]", Short: "Create a " + kind + " from flags or a specification", Args: cobra.MaximumNArgs(1)}
	flags := cmd.Flags()
	file := flags.StringP("file", "f", "", "YAML or JSON offering specification")
	var flagSpec offeringSpec
	var description string
	var key int
	flags.StringVarP(&description, "description", "d", "", "Offering description")
	flags.StringVar(&flagSpec.Allocator, "allocator-strategy", "", "Server allocator strategy")
	flags.IntVar(&key, "sort-key", 0, "Sort key (persisted for disk offerings)")
	flags.StringVar(&flagSpec.Type, "type", "", "Offering type")
	flags.StringVar(&flagSpec.ID, "resource-uuid", "", "New offering UUID (generated when omitted)")
	flags.StringSliceVar(&flagSpec.Tags, "tag", nil, "Existing tag UUIDs")
	flags.StringSliceVar(&flagSpec.SystemTags, "system-tag", nil, "System tags")
	flags.StringSliceVar(&flagSpec.UserTags, "user-tag", nil, "User tags")
	specKind := "DiskOffering"
	if collection == management.DiskOfferings {
		flags.StringVarP(&flagSpec.DiskSize, "size", "s", "", "Disk size (bytes or a binary unit)")
	} else {
		specKind = "InstanceOffering"
		flags.IntVarP(&flagSpec.CPU, "cpu", "c", 0, "Number of virtual CPUs")
		flags.StringVarP(&flagSpec.Memory, "memory", "m", "", "VM memory (bytes or a binary unit)")
		flags.StringVar(&flagSpec.Reserved, "reserved-memory", "", "Reserved memory (bytes or a binary unit)")
	}
	yes := flags.BoolP("yes", "y", false, "Confirm creation")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || flags.Changed("file") && *file == "" {
			return output.Failure(output.Usage, "Specify a valid file path and positive timeout.")
		}
		if err := o.requireConfirmation(cmd, kind+" creation", *preview, *yes); err != nil {
			return err
		}
		var spec offeringSpec
		var err error
		if *file != "" {
			spec, err = readOfferingFile(*file, specKind)
			if err != nil {
				return err
			}
		}
		if len(args) != 0 {
			spec.Name = args[0]
		}
		for _, item := range []struct {
			flag        string
			value       string
			destination *string
		}{
			{"size", flagSpec.DiskSize, &spec.DiskSize}, {"memory", flagSpec.Memory, &spec.Memory},
			{"reserved-memory", flagSpec.Reserved, &spec.Reserved}, {"allocator-strategy", flagSpec.Allocator, &spec.Allocator},
			{"type", flagSpec.Type, &spec.Type}, {"resource-uuid", flagSpec.ID, &spec.ID},
		} {
			if flags.Changed(item.flag) {
				*item.destination = item.value
			}
		}
		if flags.Changed("cpu") {
			spec.CPU = flagSpec.CPU
		}
		if flags.Changed("description") {
			spec.Note = &description
		}
		if flags.Changed("sort-key") {
			spec.SortKey = &key
		}
		if flags.Changed("tag") {
			spec.Tags = flagSpec.Tags
		}
		if flags.Changed("system-tag") {
			spec.SystemTags = flagSpec.SystemTags
		}
		if flags.Changed("user-tag") {
			spec.UserTags = flagSpec.UserTags
		}
		if spec.ID == "" && !flags.Changed("resource-uuid") {
			spec.ID, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		change, target, err := offeringCreateParams(spec, collection)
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
		if err := requireUnusedResource(ctx, cli, collection, spec.ID); err != nil {
			return err
		}
		result := serviceActionResult{Operation: "create", Kind: kind, UUID: spec.ID, Status: "skipped", Target: target}
		if *preview {
			return o.printServiceAction(cmd, result)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Create", contextName, kind+" "+spec.ID, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceAction(cmd, result)
		}
		outcome, err := cli.CreateOffering(ctx, collection, spec.ID, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		return o.finishOfferingMetadata(ctx, cmd, cli, collection, result, nil, nil)
	}
	return cmd
}

func offeringCreateParams(spec offeringSpec, collection string) (management.OfferingCreate, management.Inventory, error) {
	change := management.OfferingCreate{}
	if strings.TrimSpace(spec.Name) == "" || !management.IsUUID(spec.ID) {
		return change, nil, output.Failure(output.Usage, "Provide a name and valid new offering UUID.")
	}
	for _, tag := range spec.Tags {
		if !management.IsUUID(tag) {
			return change, nil, output.Failure(output.Usage, "Use exact UUIDs for existing tags.")
		}
	}
	base := param.BaseParam{SystemTags: spec.SystemTags, UserTags: spec.UserTags}
	target := management.Inventory{"name": spec.Name}
	if spec.Note != nil {
		target["description"] = *spec.Note
	}
	if spec.Allocator != "" {
		target["allocatorStrategy"] = spec.Allocator
	}
	if spec.Type != "" {
		target["type"] = spec.Type
	}
	if collection == management.DiskOfferings {
		size, err := parseVolumeSize(spec.DiskSize)
		if err != nil {
			return change, nil, err
		}
		if spec.CPU != 0 || spec.Memory != "" || spec.Reserved != "" ||
			spec.Type != "" && spec.Type != "zstack" {
			return change, nil, output.Failure(output.Usage, "Use disk offering fields and type zstack when specified.")
		}
		params := param.CreateDiskOfferingParamDetail{Name: spec.Name, Description: spec.Note, DiskSize: size,
			Type: pointerIfSet(spec.Type), AllocationStrategy: pointerIfSet(spec.Allocator), ResourceUuid: &spec.ID, TagUuids: spec.Tags}
		target["diskSize"] = size
		if spec.SortKey != nil {
			if *spec.SortKey < math.MinInt32 || *spec.SortKey > math.MaxInt32 {
				return change, nil, output.Failure(output.Usage, "Disk sort key must fit a signed 32-bit integer.")
			}
			params.SortKey, target["sortKey"] = *spec.SortKey, int64(*spec.SortKey)
		}
		change.Disk = param.CreateDiskOfferingParam{BaseParam: base, Params: params}
		return change, target, nil
	}
	memory, err := parseVolumeSize(spec.Memory)
	if err != nil || memory < 16<<20 || spec.CPU < 1 || spec.CPU > 1024 || spec.DiskSize != "" {
		return change, nil, output.Failure(output.Usage, "Compute offerings require 1 to 1024 CPUs and at least 16 MiB of memory.")
	}
	if spec.SortKey != nil && *spec.SortKey != 0 {
		return change, nil, output.Failure(output.Usage, "The native compute offering API does not persist a custom sort key.")
	}
	params := param.CreateInstanceOfferingParamDetail{Name: spec.Name, Description: spec.Note, CpuNum: spec.CPU, MemorySize: memory,
		Type: pointerIfSet(spec.Type), AllocatorStrategy: pointerIfSet(spec.Allocator), ResourceUuid: &spec.ID, TagUuids: spec.Tags}
	target["cpuNum"], target["memorySize"] = int64(spec.CPU), memory
	if spec.Reserved != "" {
		var reserved int64
		if strings.TrimSpace(spec.Reserved) != "0" {
			reserved, err = parseVolumeSize(spec.Reserved)
		}
		if err != nil || reserved > memory {
			return change, nil, output.Failure(output.Usage, "Reserved memory must be between zero and the total memory.")
		}
		params.ReservedMemorySize, target["reservedMemorySize"] = &reserved, reserved
	}
	change.Instance = param.CreateInstanceOfferingParam{BaseParam: base, Params: params}
	return change, target, nil
}

func (o *options) updateStorageMetadataCommand(kind, collection string) *cobra.Command {
	cmd := &cobra.Command{Use: kind + " <name-or-uuid>", Short: "Update " + kind + " metadata and verify its inventory", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	name := flags.String("name", "", "New name")
	desc := flags.StringP("description", "d", "", "New description")
	flags.StringSlice("fields", nil, "Select resource or operation columns in table output")
	var allocator string
	if collection == management.InstanceOfferings {
		flags.StringVar(&allocator, "allocator-strategy", "", "New host allocation strategy")
	}
	exact := flags.Bool("uuid-only", false, "Require an exact UUID")
	yes := flags.BoolP("yes", "y", false, "Confirm the metadata update")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := offeringMetadataFields(collection)
		columns, err := o.actionColumns(cmd, fields)
		if err != nil {
			return err
		}
		target := management.Inventory{}
		change := management.InventoryMetadata{}
		if flags.Changed("name") {
			change.Name, target["name"] = *name, *name
		}
		if flags.Changed("description") {
			change.Description, target["description"] = desc, *desc
		}
		if flags.Changed("allocator-strategy") {
			change.Allocator, target["allocatorStrategy"] = &allocator, allocator
		}
		if len(target) == 0 || *timeout <= 0 || strings.TrimSpace(args[0]) == "" ||
			flags.Changed("name") && strings.TrimSpace(*name) == "" ||
			change.Allocator != nil && strings.TrimSpace(allocator) == "" {
			return output.Failure(output.Usage, "Specify at least one valid metadata change and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, kind+" metadata update", *preview, *yes); err != nil {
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
		row, err := cli.Resolve(ctx, collection, args[0], *exact)
		if err != nil {
			return err
		}
		id := row.Text("uuid")
		if !management.IsUUID(args[0]) {
			row, err = cli.Get(ctx, collection, id)
			if err != nil {
				return err
			}
		}
		result := serviceActionResult{Operation: "update", Kind: kind, UUID: id, Status: "skipped", Target: target}
		if columns != nil {
			result.Resource = projectMetadataPreview(collection, row, target, fields)
		}
		if *preview || offeringMatches(row, target) {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Update", contextName, kind+" "+id, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		outcome, err := cli.UpdateStorageMetadata(ctx, collection, id, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		return o.finishOfferingMetadata(ctx, cmd, cli, collection, result, row, columns)
	}
	return cmd
}

func offeringMatches(row, expected management.Inventory) bool {
	for field, value := range expected {
		switch text := value.(type) {
		case string:
			if row.Text(field) != text {
				return false
			}
		case int64:
			if row[field] != text {
				return false
			}
		case bool:
			if row[field] != text {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func offeringMetadataFields(collection string) []string {
	fields := "uuid name description type state allocatorStrategy sortKey"
	switch collection {
	case management.Volumes:
		fields = "uuid name description type state status size primaryStorageUuid diskOfferingUuid vmInstanceUuid"
	case management.DiskOfferings:
		fields += " diskSize"
	case management.InstanceOfferings:
		fields += " cpuNum memorySize reservedMemorySize"
	}
	return strings.Fields(fields)
}

func (o *options) finishOfferingMetadata(ctx context.Context, cmd *cobra.Command, cli *management.InventoryClient, collection string, result serviceActionResult, previous management.Inventory, columns []string) error {
	row, err := cli.Get(ctx, collection, result.UUID)
	if err != nil {
		return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
	}
	stable := management.Inventory{}
	var fields []string
	switch collection {
	case management.Volumes:
		fields = strings.Fields("type size")
		if previous != nil {
			for _, association := range []string{"primaryStorageUuid", "diskOfferingUuid", "vmInstanceUuid"} {
				stable[association] = previous.Text(association)
			}
		}
	case management.DiskOfferings:
		fields = strings.Fields("type diskSize allocatorStrategy sortKey")
	case management.InstanceOfferings:
		fields = strings.Fields("type cpuNum memorySize reservedMemorySize")
	}
	if previous != nil {
		for _, field := range fields {
			if value := previous[field]; value != nil {
				stable[field] = value
			}
		}
	}
	if !offeringMatches(row, result.Target) || !offeringMatches(row, stable) {
		err := output.Failure(output.Conflict, "The resource settings or attachments differ from the requested state.")
		return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
	}
	result.Status, result.Resource = "succeeded", simpleListRow(row, collection, offeringMetadataFields(collection))
	return o.printServiceActionColumns(cmd, result, columns)
}
