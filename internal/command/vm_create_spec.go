package command

import (
	"context"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type vmCreationSpec struct {
	Name             string   `yaml:"name"`
	ID               string   `yaml:"resourceUuid"`
	Image            string   `yaml:"image"`
	Offering         string   `yaml:"instanceOffering"`
	CPU              *int     `yaml:"cpuNum"`
	Memory           *string  `yaml:"memorySize"`
	RootSize         *string  `yaml:"rootDiskSize"`
	RootOffering     string   `yaml:"rootDiskOffering"`
	DataSizes        []string `yaml:"dataDiskSizes"`
	DataOfferings    []string `yaml:"dataDiskOfferings"`
	DataTemplates    []string `yaml:"dataDiskTemplates"`
	PortGroups       []string `yaml:"portGroups"`
	DefaultPortGroup string   `yaml:"defaultPortGroup"`
	L3Networks       []string `yaml:"l3Networks"`
	DefaultL3Network string   `yaml:"defaultL3Network"`
	NoNetwork        bool     `yaml:"noNetwork"`
	Zone             string   `yaml:"zone"`
	Cluster          string   `yaml:"cluster"`
	Host             string   `yaml:"host"`
	PrimaryStorage   string   `yaml:"primaryStorage"`
	Description      *string  `yaml:"description"`
	Strategy         string   `yaml:"strategy"`
	Type             string   `yaml:"type"`
	Tags             []string `yaml:"tagUuids"`
	SystemTags       []string `yaml:"systemTags"`
	UserTags         []string `yaml:"userTags"`
	RootVolumeTags   []string `yaml:"rootVolumeSystemTags"`
	DataVolumeTags   []string `yaml:"dataVolumeSystemTags"`
}

func validVMCreationSelector(value string, exact bool) bool {
	return strings.TrimSpace(value) != "" && (!exact || management.IsUUID(value))
}

func (spec *vmCreationSpec) resolveNames(ctx context.Context, client *management.InventoryClient, legacyNetworks, legacyDefault bool) (bool, error) {
	type selector struct {
		resource string
		value    *string
	}
	networkResource, defaultResource := management.PortGroups, management.PortGroups
	if legacyNetworks {
		networkResource = management.L3Networks
	}
	if legacyDefault {
		defaultResource = management.L3Networks
	}
	selectors := []selector{{management.Images, &spec.Image}, {management.InstanceOfferings, &spec.Offering},
		{management.Zones, &spec.Zone}, {management.Clusters, &spec.Cluster}, {management.Hosts, &spec.Host},
		{management.PrimaryStorages, &spec.PrimaryStorage}, {defaultResource, &spec.DefaultPortGroup}}
	for index := range spec.PortGroups {
		selectors = append(selectors, selector{networkResource, &spec.PortGroups[index]})
	}
	resolved := false
	for _, selection := range selectors {
		if *selection.value != "" && !management.IsUUID(*selection.value) {
			row, err := client.Resolve(ctx, selection.resource, *selection.value, false)
			if err != nil {
				return false, err
			}
			*selection.value = row.Text("uuid")
			resolved = true
		}
	}
	return resolved, nil
}

func readVMCreationSpec(path string) (vmCreationSpec, error) {
	var document struct {
		vmCreationSpec `yaml:",inline"`
		Kind           string          `yaml:"kind"`
		APIVersion     string          `yaml:"apiVersion"`
		Spec           *vmCreationSpec `yaml:"spec"`
		Metadata       struct {
			Name        string            `yaml:"name"`
			ID          string            `yaml:"uuid"`
			Description *string           `yaml:"description"`
			Tags        []string          `yaml:"tags"`
			Labels      map[string]string `yaml:"labels"`
		} `yaml:"metadata"`
	}
	if err := readStorageSpec(path, &document); err != nil {
		return vmCreationSpec{}, err
	}
	if document.Kind != "" && document.Kind != "Instance" {
		return vmCreationSpec{}, output.Failure(output.Usage, "Expected an Instance document.")
	}
	spec := document.vmCreationSpec
	if document.Spec != nil {
		spec = *document.Spec
		if spec.Name == "" {
			spec.Name = document.Metadata.Name
		}
		if spec.ID == "" {
			spec.ID = document.Metadata.ID
		}
		if spec.Description == nil {
			spec.Description = document.Metadata.Description
		}
		if spec.Tags == nil {
			spec.Tags = document.Metadata.Tags
		}
	}
	if spec.PortGroups != nil && spec.L3Networks != nil ||
		spec.DefaultPortGroup != "" && spec.DefaultL3Network != "" {
		return vmCreationSpec{}, output.Failure(output.Usage, "Use one field for the native port groups and one for the default port group.")
	}
	if spec.L3Networks != nil {
		spec.PortGroups = spec.L3Networks
	}
	if spec.DefaultL3Network != "" {
		spec.DefaultPortGroup = spec.DefaultL3Network
	}
	return spec, nil
}

func (spec *vmCreationSpec) applyFlags(cmd *cobra.Command, input vmCreationSpec) {
	flags := cmd.Flags()
	for _, item := range []struct {
		flag, value string
		field       *string
	}{
		{"resource-uuid", input.ID, &spec.ID}, {"image", input.Image, &spec.Image},
		{"instance-offering", input.Offering, &spec.Offering}, {"root-disk-offering", input.RootOffering, &spec.RootOffering},
		{"default-port-group", input.DefaultPortGroup, &spec.DefaultPortGroup}, {"zone", input.Zone, &spec.Zone},
		{"cluster", input.Cluster, &spec.Cluster}, {"host", input.Host, &spec.Host}, {"primary-storage", input.PrimaryStorage, &spec.PrimaryStorage},
		{"strategy", input.Strategy, &spec.Strategy}, {"type", input.Type, &spec.Type},
	} {
		if flags.Changed(item.flag) {
			*item.field = item.value
		}
	}
	for _, item := range []struct {
		flag  string
		value []string
		field *[]string
	}{
		{"data-disk-size", input.DataSizes, &spec.DataSizes}, {"data-disk-offering", input.DataOfferings, &spec.DataOfferings},
		{"data-disk-template", input.DataTemplates, &spec.DataTemplates},
		{"port-group", input.PortGroups, &spec.PortGroups}, {"tag", input.Tags, &spec.Tags},
		{"system-tag", input.SystemTags, &spec.SystemTags}, {"user-tag", input.UserTags, &spec.UserTags},
	} {
		if flags.Changed(item.flag) {
			*item.field = item.value
		}
	}
	if flags.Changed("cpu") {
		spec.CPU = input.CPU
	}
	if flags.Changed("memory") {
		spec.Memory = input.Memory
	}
	if flags.Changed("root-disk-size") {
		spec.RootSize = input.RootSize
	}
	if flags.Changed("description") {
		spec.Description = input.Description
	}
	if flags.Changed("no-network") {
		spec.NoNetwork = input.NoNetwork
	}
}
