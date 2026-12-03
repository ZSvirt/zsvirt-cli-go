package command

import (
	"context"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/network"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

var vSwitchColumns = strings.Fields("name uuid zoneUuid vSwitchType isDistributed vSwitchIndex physicalInterface virtualNetworkId type description")
var portGroupColumns = strings.Fields("name uuid vSwitchUuid l2NetworkUuid zoneUuid vlanMode vlanId vlanRanges state type description")
var nicColumns = strings.Fields("uuid vmInstanceUuid l3NetworkUuid ip mac netmask gateway ipVersion deviceId type driverType")

func simpleListRow(row management.Inventory, resource string, schema []string) management.Inventory {
	result := make(management.Inventory, len(schema))
	for _, field := range schema {
		result[field] = row[field]
	}
	if resource == management.NICs {
		for _, field := range []string{"vmInstanceUuid", "l3NetworkUuid", "ip", "mac", "netmask", "gateway", "type", "driverType"} {
			result[field] = row.Text(field)
		}
		for _, field := range []string{"ipVersion", "deviceId"} {
			if result[field] == nil {
				result[field] = 0
			}
		}
		if ips := joinedField(row["usedIps"], "ip"); ips != "" {
			result["ip"] = ips
		}
	}
	return result
}

func networkCatalogRow(row management.Inventory, resource string, schema []string) (management.Inventory, error) {
	result := simpleListRow(row, resource, schema)
	if resource == management.L2Networks {
		if result["vlan"] == nil {
			virtualID, _ := row["virtualNetworkId"].(int64)
			result["vlan"] = virtualID
		}
		return result, nil
	}
	servers, ok := row["dns"].([]any)
	if !ok && row["dns"] != nil {
		return nil, output.Failure(output.API, "The Layer 3 network returned an invalid DNS list.")
	}
	addresses := make([]string, 0, len(servers))
	for _, item := range servers {
		address, ok := item.(string)
		if !ok {
			return nil, output.Failure(output.API, "The Layer 3 network returned an invalid DNS entry.")
		}
		addresses = append(addresses, address)
	}
	result["dns"] = strings.Join(addresses, ",")
	return result, nil
}

func (o *options) describeNICCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "nic <uuid>", Short: "Show a VM NIC and its port group and vSwitch", Args: cobra.ExactArgs(1)}
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for NIC and related resource queries")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || !management.IsUUID(args[0]) {
			return output.Failure(output.Usage, "NIC detail requires an exact UUID and a positive request timeout.")
		}
		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		detail, err := network.DescribeNIC(ctx, client, args[0])
		if err != nil {
			return err
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		return o.print(cmd, detail, func(w io.Writer) error { return output.YAML(w, detail) })
	}
	return cmd
}
