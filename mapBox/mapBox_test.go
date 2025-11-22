package mapBox_test

import (
	"log"
	"protobot/mapBox"
	"protobot/olx/advItemsOlxRequest"
	"protobot/olx/transformLinkRequest"
	"testing"
)

func TestXxx(t *testing.T) {

	resp, err := transformLinkRequest.TransformLinkRequest("https://www.olx.ua/uk/nedvizhimost/kvartiry/dolgosrochnaya-arenda-kvartir/odessa/?currency=UAH&search%5Bfilter_enum_number_of_rooms_string%5D%5B0%5D=dvuhkomnatnye&search%5Bfilter_enum_number_of_rooms_string%5D%5B1%5D=trehkomnatnye&search%5Bprivate_business%5D=private")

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

	mapInfoOlx := finalResp.Data.ClientCompatibleListings.Adverts[10].Map

	mapBoxURL, err := mapBox.BuildMapboxUrl(mapInfoOlx.Lat, mapInfoOlx.Lng, float64(mapInfoOlx.Radius), float64(mapInfoOlx.Zoom), "mabboxtoken")

	if err != nil {
		t.Errorf("mapBox.BuildMapboxUrl: %s '\n", err)
		t.FailNow()
	}

	log.Println("URL: ", mapBoxURL)

}
