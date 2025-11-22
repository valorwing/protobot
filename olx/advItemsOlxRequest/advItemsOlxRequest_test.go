package advItemsOlxRequest_test

import (
	"encoding/json"
	"log"
	"protobot/olx/advItemsOlxRequest"
	"protobot/olx/transformLinkRequest"
	"testing"
)

func TestXxx(t *testing.T) {
	//поисковая ссылка
	resp, err := transformLinkRequest.TransformLinkRequest("https://www.olx.ua/uk/transport/q-%D0%92%D0%B0%D0%B7-2106/?currency=EUR&search%5Bfilter_enum_transmission_type%5D%5B0%5D=545&search%5Bfilter_enum_exterior_condition%5D%5B0%5D=minor_scratches")

	if err != nil {
		t.Errorf("transformLinkRequest error: %s '\n", err)
		t.FailNow()
	}

	log.Printf("transformLinkRequest resp: %+v \n", resp)

	finalResp, err := advItemsOlxRequest.GetNewest40Adv(resp)
	if err != nil {
		t.Errorf("GetNewest40Adv error: %s '\n", err)
		t.FailNow()
	}
	b, err := json.Marshal(finalResp)
	if err != nil {
		t.Errorf("GetNewest40Adv json error: %s '\n", err)
		t.FailNow()
	}

	log.Printf("/n %s /n", b)

}
