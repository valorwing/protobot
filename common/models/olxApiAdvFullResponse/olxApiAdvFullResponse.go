package olxApiAdvFullResponse

import (
	"encoding/json"
	"fmt"
	"log"
	"protobot/mapBox"
	"strings"
	"time"
)

type OlxApiAdvFullResponse struct {
	Data OlxApiAdvData `json:"data"`
}

type OlxApiAdvData struct {
	ClientCompatibleListings OlxClientCompatibleListings `json:"clientCompatibleListings"`
}

type OlxClientCompatibleListings struct {
	GraphQLTypename string               `json:"__typename"`
	OlxErr          *OlxApiError         `json:"error,omitempty"`
	Adverts         []OlxAdvert          `json:"data,omitempty"`
	Metadata        *OlxResponseMetadata `json:"metadata,omitempty"`
}

type OlxResponseMetadata struct {
	Promoted []int                       `json:"promoted,omitempty"`
	Sources  *OlxResponseMetadataSources `json:"source"`
}

type OlxResponseMetadataSources struct {
	Promoted []int `json:"promoted,omitempty"`
	Organic  []int `json:"organic,omitempty"`
}

type KeyedParamItem map[string]any

func (kpi KeyedParamItem) GetParamKey() (string, error) {
	retVal, ok := kpi["key"]
	if !ok {
		return "", fmt.Errorf("kpi %+v is invalid key \"key\" is not exist", kpi)
	}
	retValString, ok := retVal.(string)
	if !ok {
		return "", fmt.Errorf("kpi %+v is invalid key \"key\" is not string detected: %+v", kpi, retVal)
	}

	return retValString, nil
}

type OlxAdvert struct {
	Id              uint64             `json:"id"`
	Location        *OlxAdvertLocation `json:"location,omitempty"`
	LastRefreshTime time.Time          `json:"last_refresh_time,omitzero"`
	CreatedAtTime   time.Time          `json:"created_time"`
	IsBusiness      bool               `json:"business,omitzero"`
	Photos          []OlxPhoto         `json:"photos,omitempty"`
	Promotion       *OlxPromotionInfo  `json:"promotion,omitempty"`
	Title           string             `json:"title"`
	Status          string             `json:"status"`
	Url             string             `json:"url"`
	OfferType       string             `json:"offer_type"`
	Description     string             `json:"description"`
	Map             *OlxMapInfo        `json:"map,omitempty"`
	ValidToTime     time.Time          `json:"valid_to_time,omitzero"`
	AdvUserInfo     *OlxUserInfo       `json:"user,omitempty"`
	ExtaData        []KeyedParamItem   `json:"params,omitempty"`
}

//"https://ireland.apollo.olxcdn.com:443/v1/files/j37ov2y3mz2r2-UA/image;s={width}x{height}"

func (oa OlxAdvert) GetImagesURLS() []string {

	retVal := make([]string, 0, 20)

	for _, v := range oa.Photos {

		//scale
		width, heigth := recalcImageSize(v.Width, v.Height)

		fixedURL := v.Link
		fixedURL = strings.ReplaceAll(fixedURL, "{width}", fmt.Sprintf("%d", width))
		fixedURL = strings.ReplaceAll(fixedURL, "{height}", fmt.Sprintf("%d", heigth))
		fixedURL = strings.ReplaceAll(fixedURL, "{rotation}", fmt.Sprintf("%d", v.Rotation))
		retVal = append(retVal, fixedURL)
	}

	//add mapbox location

	if oa.Map != nil {

		if len(retVal) > 9 {
			retVal = retVal[:9]
		}

		mapBoxURL, err := mapBox.BuildMapboxUrl(oa.Map.Lat, oa.Map.Lng, float64(oa.Map.Radius), float64(oa.Map.Zoom), "mapboxtoken")
		if err != nil {
			log.Println("MapBox non fatal error: ", err)
		} else {
			retVal = append(retVal, mapBoxURL)
		}

	}
	return retVal
}

func recalcImageSize(width, height int) (int, int) {

	newWidth := width
	newHeight := height
	for newWidth > 1200 || newHeight > 1200 {
		newHeight = newHeight / 2
		newWidth = newWidth / 2
	}
	return newWidth, newHeight
}

type OlxUserInfo struct {
	About           string    `json:"about,omitempty"`
	B2CBusinessPage bool      `json:"b2c_business_page,omitempty"`
	BannerDesktop   string    `json:"banner_desktop,omitempty"`
	BannerMobile    string    `json:"banner_mobile,omitempty"`
	CompanyName     string    `json:"company_name,omitempty"`
	Created         time.Time `json:"created,omitempty"`
	UserId          uint64    `json:"id"`
	IsOnline        bool      `json:"is_online,omitempty"`
	LastSeen        time.Time `json:"last_seen,omitempty"`
	Logo            string    `json:"logo,omitempty"`
	LogoAdPage      string    `json:"logo_ad_page,omitempty"`
	Name            string    `json:"name"`
	Photo           string    `json:"photo,omitempty"`
}

type OlxMapInfo struct {
	Lat          float64 `json:"lat,omitzero"`
	Lng          float64 `json:"lon,omitzero"`
	Radius       int     `json:"radius,omitzero"`
	ShowDetailed bool    `json:"show_detailed,omitzero"`
	Zoom         int     `json:"zoom,omitzero"`
}

type OlxPromotionInfo struct {
	B2CAdPage     bool `json:"b2c_ad_page,omitzero"`
	Highlighted   bool `json:"highlighted,omitzero"`
	PremiumAdPage bool `json:"premium_ad_page,omitzero"`
	TopAd         bool `json:"top_ad,omitzero"`
	Urgent        bool `json:"urgent,omitzero"`
}

type OlxPhoto struct {
	Link     string `json:"link"`
	Height   int    `json:"height"`
	Width    int    `json:"width"`
	Rotation int    `json:"rotation"`
}

type OlxAdvertLocation struct {
	City     *OlxAdvertLocationCity     `json:"city,omitempty"`
	District *OlxAdvertLocationDistrict `json:"district,omitempty"`
	Region   *OlxAdvertLocationRegion   `json:"region,omitempty"`
}

type OlxAdvertLocationCity struct {
	Name string `json:"name,omitzero"`
}

type OlxAdvertLocationDistrict struct {
	Name string `json:"name,omitzero"`
}

type OlxAdvertLocationRegion struct {
	Name string `json:"name,omitzero"`
}

type OlxApiError map[string]any

func (olxErr *OlxApiError) String() string {
	if olxErr == nil {
		return ""
	}

	b, err := json.MarshalIndent(olxErr, "", "    ")
	if err != nil {
		return "omg... marshalling olx error failed detalis: " + err.Error()
	}
	return fmt.Sprintf("Olx API Err: %s", string(b))
}
