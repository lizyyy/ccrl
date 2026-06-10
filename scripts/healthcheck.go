package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/muety/wakapi/utils"
)

func main() {
	url := utils.BuildHealthcheckURL(
		os.Getenv("WAKAPI_HEALTHCHECK_URL"),
		os.Getenv("WAKAPI_LISTEN_IPV4"),
		os.Getenv("WAKAPI_LISTEN_IPV6"),
		os.Getenv("WAKAPI_PORT"),
	)

	client := http.Client{
		Timeout: 2 * time.Second,
	}

	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("Healthcheck failed: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("Healthcheck returned status: %d\n", resp.StatusCode)
		os.Exit(1)
	}

	os.Exit(0)
}
