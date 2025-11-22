package advItemsOlxRequest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"protobot/common/models/olxApiAdvFullResponse"
	"protobot/common/models/olxURLInfo"
	olxSlGenerator "protobot/common/utils/olxSLGenerator"

	"golang.org/x/net/http2"
)

const (
	staticGraphQLQuery = `"query ListingSearchQuery(\n  $searchParameters: [SearchParameter!] = {key: \"\", value: \"\"}\n) {\n  clientCompatibleListings(searchParameters: $searchParameters) {\n    __typename\n    ... on ListingSuccess {\n      __typename\n      data {\n        id\n        location {\n          city {\n            id\n            name\n            normalized_name\n            _nodeId\n          }\n          district {\n            id\n            name\n            normalized_name\n            _nodeId\n          }\n          region {\n            id\n            name\n            normalized_name\n            _nodeId\n          }\n        }\n        last_refresh_time\n        delivery {\n          rock {\n            active\n            mode\n            offer_id\n          }\n        }\n        created_time\n        category {\n          id\n          type\n          _nodeId\n        }\n        contact {\n          courier\n          chat\n          name\n          negotiation\n          phone\n        }\n        business\n        omnibus_pushup_time\n        photos {\n          link\n          height\n          rotation\n          width\n        }\n        promotion {\n          highlighted\n          top_ad\n          options\n          premium_ad_page\n          urgent\n          b2c_ad_page\n        }\n        protect_phone\n        shop {\n          subdomain\n        }\n        title\n        status\n        url\n        user {\n          id\n          uuid\n          _nodeId\n          about\n          b2c_business_page\n          banner_desktop\n          banner_mobile\n          company_name\n          created\n          is_online\n          last_seen\n          logo\n          logo_ad_page\n          name\n          other_ads_enabled\n          photo\n          seller_type\n          social_network_account_type\n        }\n        offer_type\n        params {\n          key\n          name\n          type\n          value {\n            __typename\n            ... on GenericParam {\n              key\n              label\n            }\n            ... on CheckboxesParam {\n              label\n              checkboxParamKey: key\n            }\n            ... on PriceParam {\n              value\n              type\n              previous_value\n              previous_label\n              negotiable\n              label\n              currency\n              converted_value\n              converted_previous_value\n              converted_currency\n              arranged\n              budget\n            }\n            ... on SalaryParam {\n              from\n              to\n              arranged\n              converted_currency\n              converted_from\n              converted_to\n              currency\n              gross\n              type\n            }\n            ... on ErrorParam {\n              message\n            }\n          }\n        }\n        _nodeId\n        description\n        external_url\n        key_params\n        partner {\n          code\n        }\n        map {\n          lat\n          lon\n          radius\n          show_detailed\n          zoom\n        }\n        safedeal {\n          allowed_quantity\n          weight_grams\n        }\n        valid_to_time\n      }\n      metadata {\n        filter_suggestions {\n          category\n          label\n          name\n          type\n          unit\n          values {\n            label\n            value\n          }\n          constraints {\n            type\n          }\n          search_label\n          option {\n            ranges\n            order\n            orderForSearch\n            fakeCategory\n          }\n        }\n        x_request_id\n        search_id\n        total_elements\n        visible_total_count\n        source\n        search_suggestion {\n          url\n          type\n          changes {\n            category_id\n            city_id\n            distance\n            district_id\n            query\n            region_id\n            strategy\n            excluded_category_id\n          }\n        }\n        facets {\n          category {\n            id\n            count\n            label\n            url\n          }\n          category_id_1 {\n            count\n            id\n            label\n            url\n          }\n          category_id_2 {\n            count\n            id\n            label\n            url\n          }\n          category_without_exclusions {\n            count\n            id\n            label\n            url\n          }\n          category_id_3_without_exclusions {\n            id\n            count\n            label\n            url\n          }\n          city {\n            count\n            id\n            label\n            url\n          }\n          district {\n            count\n            id\n            label\n            url\n          }\n          owner_type {\n            count\n            id\n            label\n            url\n          }\n          region {\n            id\n            count\n            label\n            url\n          }\n          scope {\n            id\n            count\n            label\n            url\n          }\n        }\n        new\n        promoted\n      }\n      links {\n        first {\n          href\n        }\n        next {\n          href\n        }\n        previous {\n          href\n        }\n        self {\n          href\n        }\n      }\n    }\n    ... on ListingError {\n      __typename\n      error {\n        code\n        detail\n        status\n        title\n        validation {\n          detail\n          field\n          title\n        }\n      }\n    }\n  }\n}\n"`
)

func GetNewest40Adv(info *olxURLInfo.OlxURLInfo) (*olxApiAdvFullResponse.OlxApiAdvFullResponse, error) {

	searchParametersMap := map[string]any{}
	if info.QueryKV != nil {

		for k, v := range info.QueryKV {

			switch v := v.(type) {
			case float64:
				if v == float64(int64(v)) {
					searchParametersMap[k] = fmt.Sprintf("%d", int64(v))
				} else {
					searchParametersMap[k] = fmt.Sprintf("%g", v)
				}
			case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
				searchParametersMap[k] = fmt.Sprintf("%d", v)
			case string:
				searchParametersMap[k] = v
			}

		}
	}
	searchParametersMap["offset"] = "0"
	searchParametersMap["limit"] = "40"
	// searchParametersMap["filter_refiners"] = "spell_checker"
	searchParametersMap["sl"] = olxSlGenerator.GetSL()
	searchParametersMap["sort_by"] = "created_at:desc"

	requestBodyMap := map[string]any{}
	requestBodyMap["query"] = json.RawMessage([]byte(staticGraphQLQuery))
	requestVariables := map[string]any{}
	requestVariablesSearchParameters := make([]map[string]any, 0, len(searchParametersMap))
	for k, v := range searchParametersMap {
		requestVariablesSearchParameters = append(requestVariablesSearchParameters, map[string]any{
			"key":   k,
			"value": v,
		})
	}
	requestVariables["searchParameters"] = requestVariablesSearchParameters
	requestBodyMap["variables"] = requestVariables

	requestBody, err := json.Marshal(requestBodyMap)
	if err != nil {
		return nil, fmt.Errorf("GetNewest40Adv error build body err: %s", err)
	}

	transport := &http2.Transport{}

	client := &http.Client{
		Transport: transport,
	}

	httpReq, err := http.NewRequest("POST", "https://www.olx.ua/apigateway/graphql", bytes.NewReader(requestBody))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 6.0; Nexus 5 Build/MRA58N) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Mobile Safari/537.36")
	httpReq.Header.Set("X-Client", "DESKTOP")
	httpReq.Header.Set("Referer", info.FixedReferedURL)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept-Language", "uk")
	httpReq.Header.Set("X-Platform-Type", "mobile-html5")
	httpReq.Header.Set("Version", "v1.19")
	httpReq.Header.Set("DNT", "1")
	httpReq.Header.Set("Sec-GPC", "1")
	httpReq.Header.Set("Sec-Fetch-Dest", "empty")
	httpReq.Header.Set("Sec-Fetch-Mode", "cors")
	httpReq.Header.Set("Sec-Fetch-Site", "same-origin")
	httpReq.Header.Set("Connection", "keep-alive")
	httpReq.Header.Set("Priority", "u=4")
	httpReq.Header.Set("Pragma", "no-cache")
	httpReq.Header.Set("Cache-Control", "no-cache")
	httpReq.Header.Set("TE", "trailers")

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("GetNewest40Adv http req err: %s", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("GetNewest40Adv http resp body read err: %s", err)
	}

	// log.Printf("/n%s/n", string(body))

	var respObj *olxApiAdvFullResponse.OlxApiAdvFullResponse
	err = json.Unmarshal(body, &respObj)

	if err != nil {
		return nil, fmt.Errorf("GetNewest40Adv fail parse olxApiAdvFullResponse.OlxApiAdvFullResponse err: %s", err)
	}

	if respObj.Data.ClientCompatibleListings.OlxErr != nil {
		return nil, fmt.Errorf("OLX API ERROR JSON REPR: %s", respObj.Data.ClientCompatibleListings.OlxErr.String())
	} else {
		return respObj, nil
	}

}
