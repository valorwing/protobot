package mapBox

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
)

func circlePolygon(lng, lat float64, radiusMeters float64, steps int) [][2]float64 {
	const earth = 6378137.0

	coords := make([][2]float64, 0, steps+1)
	for i := 0; i <= steps; i++ {
		angle := 2 * math.Pi * float64(i) / float64(steps)
		dx := radiusMeters * math.Cos(angle)
		dy := radiusMeters * math.Sin(angle)

		dLng := dx / (earth * math.Cos(lat*math.Pi/180))
		dLat := dy / earth

		newLng := lng + dLng*180/math.Pi
		newLat := lat + dLat*180/math.Pi

		coords = append(coords, [2]float64{newLng, newLat})
	}
	return coords
}

func BuildMapboxUrl(lat, lng, radius, zoom float64, token string) (string, error) {

	finalRadius := radius * 500

	circle := circlePolygon(lng, lat, finalRadius, 64)

	geo := map[string]interface{}{
		"type": "FeatureCollection",
		"features": []interface{}{
			map[string]interface{}{
				"type": "Feature",
				"properties": map[string]interface{}{
					"stroke":       "#ff0000",
					"stroke-width": 2,
					"fill":         "#ff0000",
					"fill-opacity": 0.3,
				},
				"geometry": map[string]interface{}{
					"type":        "Polygon",
					"coordinates": [][][2]float64{circle},
				},
			},
			map[string]interface{}{
				"type": "Feature",
				"properties": map[string]interface{}{
					"marker-size":  "small",
					"marker-color": "#ff0000",
				},
				"geometry": map[string]interface{}{
					"type":        "Point",
					"coordinates": []float64{lng, lat},
				},
			},
		},
	}

	geoJsonBytes, _ := json.Marshal(geo)
	encoded := url.QueryEscape(string(geoJsonBytes))

	url := fmt.Sprintf(
		"https://api.mapbox.com/styles/v1/mapbox/streets-v12/static/geojson(%s)/%f,%f,%.1f/600x600?access_token=%s",
		encoded,
		lng, lat, zoom,
		token,
	)

	return url, nil
}
