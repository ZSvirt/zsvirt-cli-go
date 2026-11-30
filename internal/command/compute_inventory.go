package command

import (
	"strings"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

var clusterColumns = strings.Fields("name uuid description state hypervisorType zoneUuid type architecture")
var diskColumns = strings.Fields("name uuid description primaryStorageUuid vmInstanceUuid lastVmInstanceUuid diskOfferingUuid rootImageUuid installPath type format size sizeBytes actualSize actualSizeBytes deviceId state status isShareable lastDetachDate attached")

func diskListRow(row management.Inventory) (management.Inventory, error) {
	result := simpleListRow(row, management.Volumes, diskColumns)
	for _, metric := range []string{"size", "actualSize"} {
		number, valid := row[metric].(int64)
		if row[metric] != nil && (!valid || number < 0) {
			return nil, output.Failure(output.API, "The disk response contains an invalid byte count.")
		}
		result[metric+"Bytes"] = row[metric]
		result[metric] = formatBytes(number)
	}
	result["attached"] = "No"
	if row.Text("vmInstanceUuid") != "" {
		result["attached"] = "Yes"
	}
	return result, nil
}
