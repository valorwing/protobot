package protobotUser

import (
	"protobot/common/models/olxURLInfo"
	"time"
)

type ProtobotUser struct {
	Id                       int64                   `json:"id"`
	URLs                     []olxURLInfo.OlxURLInfo `json:"urls"`
	LastServerSideSendedTime time.Time               `json:"last_server_side_sended"`
	LastSendedMap            map[string]uint64       `json:"last_sended"`
}
