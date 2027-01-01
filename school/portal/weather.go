package portal

import (
	"context"
	"net/url"
)

// Weather is the Hefei weather panel on the portal home screen.
type Weather struct {
	Location struct {
		City     string `json:"city"`
		Province string `json:"province"`
		Name     string `json:"name"`
	} `json:"location"`
	Now       WeatherObservation `json:"now"`
	Forecasts []DailyForecast    `json:"forecasts,omitempty"`
	Hours     []HourlyForecast   `json:"forecast_hours,omitempty"`
	Alerts    []WeatherAlert     `json:"alerts,omitempty"`
	Indexes   []WeatherIndex     `json:"indexes,omitempty"`
}

type WeatherObservation struct {
	Text        string  `json:"text"`
	Temperature float64 `json:"temp"`
	FeelsLike   float64 `json:"feels_like"`
	Humidity    float64 `json:"rh"`
	Wind        string  `json:"wind_class"`
	Direction   string  `json:"wind_dir"`
	Rain        float64 `json:"prec_1h"`
	Visibility  float64 `json:"vis"`
	AQI         int     `json:"aqi"`
	PM25        float64 `json:"pm25"`
	PM10        float64 `json:"pm10"`
	Updated     string  `json:"uptime"`
}

type DailyForecast struct {
	Date           string  `json:"date"`
	Day            string  `json:"text_day"`
	Night          string  `json:"text_night"`
	High           float64 `json:"high"`
	Low            float64 `json:"low"`
	DayWind        string  `json:"wc_day"`
	NightWind      string  `json:"wc_night"`
	DayDirection   string  `json:"wd_day"`
	NightDirection string  `json:"wd_night"`
}

type HourlyForecast struct {
	Time        string  `json:"data_time"`
	Text        string  `json:"text"`
	Temperature float64 `json:"temp_fc"`
	Wind        string  `json:"wind_class"`
	Direction   string  `json:"wind_dir"`
	Rain        float64 `json:"prec_1h"`
	Probability float64 `json:"pop"`
}

type WeatherAlert struct {
	Title       string `json:"title"`
	Description string `json:"desc"`
	Type        string `json:"type"`
	Level       string `json:"level"`
}

type WeatherIndex struct {
	Name   string `json:"name"`
	Brief  string `json:"brief"`
	Detail string `json:"detail"`
}

func (c *Client) Weather(ctx context.Context, _ Empty) (Weather, error) {
	data, err := getHomeData[struct {
		Status *int     `json:"status"`
		Result *Weather `json:"result"`
	}](ctx, c, "/site/v4/weatherInfo", url.Values{"district_id": {"340100"}, "data_type": {"all"}})
	if err != nil {
		return Weather{}, err
	}
	if data.Status == nil || *data.Status != 0 || data.Result == nil || data.Result.Now.Text == "" {
		return Weather{}, ErrResponse
	}
	return *data.Result, nil
}

func weatherOperations() []Operation {
	return []Operation{operation("home.weather", "合肥实况、预报和预警", (*Client).Weather)}
}
