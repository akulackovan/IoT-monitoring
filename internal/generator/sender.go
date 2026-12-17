package generator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"iot-monitoring/internal/model"
)

func SendTelemetry(
	client *http.Client,
	serverURL string,
	point model.Telemetry,
) error {
	data, err := json.Marshal(point)
	if err != nil {
		return err
	}

	resp, err := client.Post(
		serverURL,
		"application/json",
		bytes.NewBuffer(data),
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("server returned: %s", resp.Status)
	}

	return nil
}
