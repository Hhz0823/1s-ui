package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util/common"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

const maxWarpResponseBytes = 1 << 20

var warpHTTPClient = &http.Client{Timeout: 20 * time.Second}

type WarpService struct{}

func (s *WarpService) getWarpInfo(deviceId string, accessToken string) ([]byte, error) {
	url := fmt.Sprintf("https://api.cloudflareclient.com/v0a2158/reg/%s", deviceId)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := warpHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("warp info request returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWarpResponseBytes))
	if err != nil {
		return nil, err
	}

	return body, nil
}

func (s *WarpService) RegisterWarp(ep *model.Endpoint) error {
	tos := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	privateKey, err := wgtypes.GenerateKey()
	if err != nil {
		return err
	}
	publicKey := privateKey.PublicKey().String()
	hostName, _ := os.Hostname()

	payload, err := json.Marshal(map[string]string{
		"key":   publicKey,
		"tos":   tos,
		"type":  "PC",
		"model": "s-ui",
		"name":  hostName,
	})
	if err != nil {
		return err
	}
	url := "https://api.cloudflareclient.com/v0a2158/reg"

	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		return err
	}

	req.Header.Add("CF-Client-Version", "a-7.21-0721")
	req.Header.Add("Content-Type", "application/json")

	resp, err := warpHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("warp registration returned status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWarpResponseBytes))
	if err != nil {
		return err
	}

	var rspData struct {
		ID      string `json:"id"`
		Token   string `json:"token"`
		Account struct {
			License string `json:"license"`
		} `json:"account"`
	}
	if err = json.Unmarshal(body, &rspData); err != nil {
		return err
	}
	if rspData.ID == "" || rspData.Token == "" || rspData.Account.License == "" {
		logger.Debug("Error accessing WARP registration fields.")
		return common.NewError("invalid WARP registration response")
	}

	warpInfo, err := s.getWarpInfo(rspData.ID, rspData.Token)
	if err != nil {
		return err
	}

	var warpDetails struct {
		Config struct {
			ClientID  string `json:"client_id"`
			Interface struct {
				Addresses struct {
					V4 string `json:"v4"`
					V6 string `json:"v6"`
				} `json:"addresses"`
			} `json:"interface"`
			Peers []struct {
				PublicKey string `json:"public_key"`
				Endpoint  struct {
					Host string `json:"host"`
				} `json:"endpoint"`
			} `json:"peers"`
		} `json:"config"`
	}
	if err = json.Unmarshal(warpInfo, &warpDetails); err != nil {
		return err
	}
	if len(warpDetails.Config.Peers) == 0 {
		return common.NewError("WARP response contained no peers")
	}
	peer := warpDetails.Config.Peers[0]
	peerEpAddress, peerEpPort, err := net.SplitHostPort(peer.Endpoint.Host)
	if err != nil {
		return err
	}
	peerPort, err := strconv.Atoi(peerEpPort)
	if err != nil {
		return err
	}
	reserved := s.getReserved(warpDetails.Config.ClientID)
	v4 := warpDetails.Config.Interface.Addresses.V4
	v6 := warpDetails.Config.Interface.Addresses.V6
	if v4 == "" || v6 == "" || peer.PublicKey == "" {
		return common.NewError("incomplete WARP interface or peer configuration")
	}

	peers := []map[string]interface{}{
		{
			"address":     peerEpAddress,
			"port":        peerPort,
			"public_key":  peer.PublicKey,
			"allowed_ips": []string{"0.0.0.0/0", "::/0"},
			"reserved":    reserved,
		},
	}

	warpData := map[string]interface{}{
		"access_token": rspData.Token,
		"device_id":    rspData.ID,
		"license_key":  rspData.Account.License,
	}

	ep.Ext, err = json.MarshalIndent(warpData, "", "  ")
	if err != nil {
		return err
	}

	var epOptions map[string]interface{}
	err = json.Unmarshal(ep.Options, &epOptions)
	if err != nil {
		return err
	}
	epOptions["private_key"] = privateKey.String()
	epOptions["address"] = []string{fmt.Sprintf("%s/32", v4), fmt.Sprintf("%s/128", v6)}
	epOptions["listen_port"] = 0
	// Keep WARP as a sing-box userspace endpoint. Routes must opt in explicitly.
	epOptions["system"] = false
	epOptions["peers"] = peers

	ep.Options, err = json.MarshalIndent(epOptions, "", "  ")
	return err
}

func (s *WarpService) getReserved(clientID string) []int {
	var reserved []int
	decoded, err := base64.StdEncoding.DecodeString(clientID)
	if err != nil {
		return nil
	}

	hexString := ""
	for _, char := range decoded {
		hex := fmt.Sprintf("%02x", char)
		hexString += hex
	}

	for i := 0; i < len(hexString); i += 2 {
		hexByte := hexString[i : i+2]
		decValue, err := strconv.ParseInt(hexByte, 16, 32)
		if err != nil {
			return nil
		}
		reserved = append(reserved, int(decValue))
	}

	return reserved
}

func (s *WarpService) SetWarpLicense(old_license string, ep *model.Endpoint) error {
	var warpData map[string]string
	err := json.Unmarshal(ep.Ext, &warpData)
	if err != nil {
		return err
	}

	if warpData["license_key"] == old_license {
		return nil
	}

	url := fmt.Sprintf("https://api.cloudflareclient.com/v0a2158/reg/%s/account", warpData["device_id"])
	payload, err := json.Marshal(map[string]string{"license": warpData["license_key"]})
	if err != nil {
		return err
	}

	req, err := http.NewRequest("PUT", url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+warpData["access_token"])
	req.Header.Set("Content-Type", "application/json")

	resp, err := warpHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWarpResponseBytes))
	if err != nil {
		return err
	}
	var response struct {
		Success *bool `json:"success"`
		Errors  []struct {
			Code    any    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err = json.Unmarshal(body, &response); err != nil {
		return err
	}

	if response.Success != nil && !*response.Success {
		if len(response.Errors) > 0 {
			return common.NewError(response.Errors[0].Code, response.Errors[0].Message)
		}
		return common.NewError("WARP license update rejected")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("warp license update returned status %d", resp.StatusCode)
	}

	return nil
}
