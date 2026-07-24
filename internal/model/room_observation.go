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

// RoomObservationBed embeds the persisted patient row so its JSON remains
// compatible with the bed-card fields consumed by the migrated Vue page.
// Empty beds have a nil Patient and therefore expose no invented patient data.
type RoomObservationBed struct {
	*Patient
	BedID      int64  `json:"bedid"`
	ProjectID  int64  `json:"projectId"`
	BedNum     string `json:"bedNum"`
	BedPlace   string `json:"bedPlace"`
	Type       string `json:"type"`
	OrderNum   int    `json:"orderNum"`
	AssignedAt string `json:"assignedAt,omitempty"`
	// PatientVersion remains distinct from the bed inventory version used by assignment updates.
	PatientVersion int64 `json:"patientVersion,omitempty"`
	Version        int64 `json:"version"`
}

type RoomObservationBedListQuery struct {
	InBed bool
}

// RoomObservationBedInput is the project-scoped bed inventory contract.
// Patient assignment is managed by the dedicated assignment endpoints.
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

func ValidateRoomObservationClear(input RoomObservationClearInput) error {
	if input.BedID <= 0 || input.EmgSeq <= 0 || input.Version <= 0 {
		return errors.New("bedId, emgSeq and version must be positive")
	}
	return nil
}

func (input *RoomObservationBedInput) Normalize() {
	input.BedNum = strings.TrimSpace(input.BedNum)
	input.BedPlace = strings.TrimSpace(input.BedPlace)
	input.Type = strings.TrimSpace(input.Type)
}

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
