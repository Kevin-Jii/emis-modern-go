// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：room_observation.go
// 功能说明：定义抢救留观相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"fmt"
	"strings"
)

const RoomObservationPermissionModule = "MENU_ROOM_OBSERVATION"

const (
	RoomObservationBedTypeObservation   = "290"
	RoomObservationBedTypeRescue        = "291"
	RoomObservationBedTypeResuscitation = "292"
	RoomObservationBedTypeFever         = "293"
)

// RoomObservationBed 定义抢救留观留观床位使用的数据结构。
type RoomObservationBed struct {
	*Patient
	BedID      int64  `json:"bedid"`
	ProjectID  int64  `json:"projectId"`
	BedNum     string `json:"bedNum"`
	BedPlace   string `json:"bedPlace"`
	Type       string `json:"type"`
	OrderNum   int    `json:"orderNum"`
	AssignedAt string `json:"assignedAt,omitempty"`
	// PatientVersion 表示患者版本，具体取值受所属结构的业务规则约束。
	PatientVersion int64 `json:"patientVersion,omitempty"`
	Version        int64 `json:"version"`
}

type RoomObservationBedListQuery struct {
	InBed bool
}

// RoomObservationBedInput 定义抢救留观留观床位输入使用的数据结构。
type RoomObservationBedInput struct {
	BedNum   string `json:"bedNum"`
	BedPlace string `json:"bedPlace"`
	Type     string `json:"type"`
	OrderNum int    `json:"orderNum"`
	Version  int64  `json:"version,omitempty"`
}

type RoomObservationMoveInput struct {
	OldBedID   int64 `json:"oldBedId"`
	NewBedID   int64 `json:"newBedId"`
	EmgSeq     int64 `json:"emgSeq"`
	OldVersion int64 `json:"oldBedVersion"`
	NewVersion int64 `json:"newBedVersion"`
}

type RoomObservationClearInput struct {
	BedID   int64 `json:"bedId"`
	EmgSeq  int64 `json:"emgSeq"`
	Version int64 `json:"version"`
}

type RoomObservationMoveResult struct {
	OldBedID   int64 `json:"oldBedId"`
	NewBedID   int64 `json:"newBedId"`
	EmgSeq     int64 `json:"emgSeq"`
	OldVersion int64 `json:"oldBedVersion"`
	NewVersion int64 `json:"newBedVersion"`
}

type RoomObservationClearResult struct {
	BedID   int64 `json:"bedId"`
	EmgSeq  int64 `json:"emgSeq"`
	Version int64 `json:"version"`
}

type RoomObservationAuditEvent struct {
	Module string
	Action string
	Method string
	Path   string
	IP     string
	Detail string
}

// ValidateRoomObservationMove 校验抢救留观，并保持调用方约定的输入、输出和错误边界。
func ValidateRoomObservationMove(input RoomObservationMoveInput) error {
	if input.OldBedID <= 0 || input.NewBedID <= 0 || input.EmgSeq <= 0 {
		return errors.New("oldBedId, newBedId and emgSeq must be positive")
	}
	if input.OldBedID == input.NewBedID {
		return errors.New("oldBedId and newBedId must be different")
	}
	if input.OldVersion <= 0 || input.NewVersion <= 0 {
		return errors.New("oldBedVersion and newBedVersion must be positive")
	}
	return nil
}

// ValidateRoomObservationClear 校验抢救留观，并保持调用方约定的输入、输出和错误边界。
func ValidateRoomObservationClear(input RoomObservationClearInput) error {
	if input.BedID <= 0 || input.EmgSeq <= 0 || input.Version <= 0 {
		return errors.New("bedId, emgSeq and version must be positive")
	}
	return nil
}

// Normalize 去除抢救留观床位编号、位置和类型字段的首尾空白。
func (input *RoomObservationBedInput) Normalize() {
	input.BedNum = strings.TrimSpace(input.BedNum)
	input.BedPlace = strings.TrimSpace(input.BedPlace)
	input.Type = strings.TrimSpace(input.Type)
}

// ValidateRoomObservationBedInput 校验抢救留观床位输入，并保持调用方约定的输入、输出和错误边界。
func ValidateRoomObservationBedInput(input RoomObservationBedInput, requireVersion bool) error {
	if input.BedNum == "" {
		return errors.New("bedNum is required")
	}
	if len([]rune(input.BedNum)) > 64 {
		return errors.New("bedNum must not exceed 64 characters")
	}
	if len([]rune(input.BedPlace)) > 150 {
		return errors.New("bedPlace must not exceed 150 characters")
	}
	if _, ok := RoomObservationPatientBedColumn(input.Type); !ok {
		return fmt.Errorf("unsupported bed type %q", input.Type)
	}
	if input.OrderNum < 0 {
		return errors.New("orderNum must not be negative")
	}
	if requireVersion && input.Version <= 0 {
		return errors.New("version must be positive")
	}
	return nil
}

// RoomObservationPatientBedColumn 执行抢救留观患者床位，并保持调用方约定的输入、输出和错误边界。
func RoomObservationPatientBedColumn(bedType string) (string, bool) {
	switch strings.TrimSpace(bedType) {
	case RoomObservationBedTypeObservation:
		return "lg_bed_nam", true
	case RoomObservationBedTypeRescue:
		return "lq_bed_nam", true
	case RoomObservationBedTypeResuscitation:
		return "fss_bed_nam", true
	case RoomObservationBedTypeFever:
		return "frlg_bed_nam", true
	default:
		return "", false
	}
}
