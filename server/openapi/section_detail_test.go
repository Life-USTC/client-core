package openapi_test

import (
	"testing"

	"github.com/Life-USTC/client-core/server"
	"github.com/Life-USTC/client-core/server/openapi"
)

func TestSectionDetailMeetingRooms(t *testing.T) {
	payload := []byte(`{"schedules":[
		{"roomId":1,"room":{"id":1,"jwId":10,"code":"A101","nameCn":"一教101","nameEn":"Room 101","namePrimary":"Room 101","nameSecondary":"一教101"}},
		{"roomId":null,"room":null,"customPlace":"东校区体育场"},
		{"roomId":1}
	]}`)
	detail, err := server.DecodeModel[openapi.SectionDetailSchema](payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Schedules) != 3 {
		t.Fatalf("expected three meetings, got %d", len(detail.Schedules))
	}
	assigned, custom, legacy := detail.Schedules[0], detail.Schedules[1], detail.Schedules[2]
	room := assigned.Room
	if room == nil || assigned.RoomId == nil || room.Id != *assigned.RoomId || room.JwId != 10 || room.Code != "A101" {
		t.Fatalf("room identity lost: %+v", assigned)
	}
	if room.NamePrimary != "Room 101" || room.NameSecondary == nil || *room.NameSecondary != "一教101" {
		t.Fatalf("localized labels lost: %+v", room)
	}
	if custom.Room != nil || custom.RoomId != nil || custom.CustomPlace == nil || *custom.CustomPlace != "东校区体育场" {
		t.Fatalf("unexpected custom location: %+v", custom)
	}
	if legacy.Room != nil || legacy.RoomId == nil || *legacy.RoomId != 1 {
		t.Fatalf("older meeting response changed: %+v", legacy)
	}
}
