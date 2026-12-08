package apis

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/sfarosu/go-tooling-portal/internal/logger"
	"github.com/sfarosu/go-tooling-portal/internal/service"
)

// TimeConverterInput is the request structure for the /api/timeconverter endpoint.
type TimeConverterInput struct {
	// Body contains the main input fields for the time conversion.
	Body struct {
		EpochToHumanMode bool   `json:"epochToHumanMode,omitempty" doc:"Convert from epoch to human time" enum:"true,false"`
		HumanToEpochMode bool   `json:"humanToEpochMode,omitempty" doc:"Convert from human to epoch time" enum:"true,false"`
		EpochTime        int64  `json:"epochTime" doc:"Epoch timestamp in the specified precision"`
		Precision        string `json:"precision,omitempty" doc:"Epoch timestamp unit" enum:"seconds,millis,micros"`
		Year             int    `json:"year" doc:"Year for human time conversion"`
		Month            int    `json:"month" doc:"Month for human time conversion (1-12)"`
		Day              int    `json:"day" doc:"Day for human time conversion (1-31)"`
		Hour             int    `json:"hour" doc:"Hour for human time conversion (0-23)"`
		Minute           int    `json:"minute" doc:"Minute for human time conversion (0-59)"`
		Second           int    `json:"second" doc:"Second for human time conversion (0-59)"`
		Millisecond      int    `json:"millisecond,omitempty" doc:"Millisecond portion of the second (0-999)" minimum:"0" maximum:"999"`
		Microsecond      int    `json:"microsecond,omitempty" doc:"Additional microseconds within the millisecond (0-999)" minimum:"0" maximum:"999"`
		Timezone         string `json:"timezone" example:"UTC" doc:"IANA timezone identifier (e.g., UTC, America/New_York, Europe/Paris)" minLength:"2"`
	}
}

// TimeConverterOutput is the response structure for the /api/timeconverter endpoint.
type TimeConverterOutput struct {
	Body struct {
		Timezone                         string `json:"timezone"`
		EpochToHuman                     bool   `json:"epochToHuman"`
		HumanToEpoch                     bool   `json:"humanToEpoch"`
		CurrentUTCEpochTimeSeconds       int64  `json:"currentUTCEpochTimeSeconds"`
		CurrentUTCEpochTimeMilli         int64  `json:"currentUTCEpochTimeMilli"`
		CurrentUTCEpochTimeMicro         int64  `json:"currentUTCEpochTimeMicro"`
		CurrentUTCHumanTime              string `json:"currentUTCHumanTime"`
		CurrentLOCALHumanTime            string `json:"currentLOCALHumanTime"`
		ConvertedEpochToHumanUTC         string `json:"convertedEpochToHumanUTC"`
		ConvertedEpochToHumanLOCAL       string `json:"convertedEpochToHumanLOCAL"`
		ConvertedHumanToEpochTimeSeconds int64  `json:"convertedHumanToEpochTimeSeconds"`
		ConvertedHumanToEpochTimeMilli   int64  `json:"convertedHumanToEpochTimeMilli"`
		ConvertedHumanToEpochTimeMicro   int64  `json:"convertedHumanToEpochTimeMicro"`
		ConvertedHumanToEpochTimeNano    int64  `json:"convertedHumanToEpochTimeNano"`
	}
}

// RegisterTimeConverter registers the /api/timeconverter endpoint with the given Huma API
func RegisterTimeConverter(api huma.API) {
	huma.Register(api, withMCPTool(huma.Operation{
		OperationID:   "time-converter",
		Summary:       "Convert epoch and human-readable time (JSON)",
		Description:   "Converts an epoch timestamp to a date and time, or a date and time to an epoch timestamp, using the selected IANA timezone.",
		Method:        http.MethodPost,
		Path:          "/api/timeconverter",
		DefaultStatus: http.StatusOK,
		Tags:          []string{"Time Converter"},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "JSON response containing the converted time values.",
			},
			"400": {
				Description: "Bad request - invalid input.",
			},
		},
	}, "Convert between epoch timestamps and human-readable time in an IANA timezone."), func(ctx context.Context, input *TimeConverterInput) (*TimeConverterOutput, error) {
		// Create service request from input
		req := &service.TimeConvertRequest{
			EpochToHumanMode: input.Body.EpochToHumanMode,
			EpochTime:        input.Body.EpochTime,
			Precision:        input.Body.Precision,
			HumanToEpochMode: input.Body.HumanToEpochMode,
			Year:             input.Body.Year,
			Month:            input.Body.Month,
			Day:              input.Body.Day,
			Hour:             input.Body.Hour,
			Minute:           input.Body.Minute,
			Second:           input.Body.Second,
			Millisecond:      input.Body.Millisecond,
			Microsecond:      input.Body.Microsecond,
			Timezone:         input.Body.Timezone,
		}

		// Perform time conversion
		result, err := service.TimeConvert(req)
		if err != nil {
			if logger.Logger != nil {
				logError(ctx,
					"failed to process time conversion",
					"epochToHumanMode", input.Body.EpochToHumanMode,
					"humanToEpochMode", input.Body.HumanToEpochMode,
					"timezone", input.Body.Timezone,
					"error", err,
				)
			}
			return nil, huma.Error400BadRequest("time conversion failed: " + err.Error())
		}

		// Map result to output
		resp := &TimeConverterOutput{}
		resp.Body.Timezone = result.Timezone
		resp.Body.EpochToHuman = result.EpochToHuman
		resp.Body.HumanToEpoch = result.HumanToEpoch
		resp.Body.CurrentUTCEpochTimeSeconds = result.CurrentUTCEpochTimeSeconds
		resp.Body.CurrentUTCEpochTimeMilli = result.CurrentUTCEpochTimeMilli
		resp.Body.CurrentUTCEpochTimeMicro = result.CurrentUTCEpochTimeMicro
		resp.Body.CurrentUTCHumanTime = result.CurrentUTCHumanTime
		resp.Body.CurrentLOCALHumanTime = result.CurrentLOCALHumanTime
		resp.Body.ConvertedEpochToHumanUTC = result.ConvertedEpochToHumanUTC.String()
		resp.Body.ConvertedEpochToHumanLOCAL = result.ConvertedEpochToHumanLOCAL.String()
		resp.Body.ConvertedHumanToEpochTimeSeconds = result.ConvertedHumanToEpochTimeSeconds
		resp.Body.ConvertedHumanToEpochTimeMilli = result.ConvertedHumanToEpochTimeMilli
		resp.Body.ConvertedHumanToEpochTimeMicro = result.ConvertedHumanToEpochTimeMicro
		resp.Body.ConvertedHumanToEpochTimeNano = result.ConvertedHumanToEpochTimeNano

		return resp, nil
	})
}
