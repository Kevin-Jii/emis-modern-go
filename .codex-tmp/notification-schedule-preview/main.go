package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/frontend"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/model"
)

var shifts = []model.PersonnelShift{
	{BanciID: 1, BanciName: "白班", StartTime: "08:00", EndTime: "16:00", Foreground: "#CFFAFE", Background: "#164E63", UseFlag: 1},
	{BanciID: 2, BanciName: "小夜", StartTime: "16:00", EndTime: "00:00", Foreground: "#EDE9FE", Background: "#4C1D95", UseFlag: 1},
	{BanciID: 3, BanciName: "大夜", StartTime: "00:00", EndTime: "08:00", Foreground: "#FDE68A", Background: "#713F12", UseFlag: 1},
	{BanciID: 4, BanciName: "门诊", StartTime: "08:00", EndTime: "17:00", Foreground: "#D1FAE5", Background: "#065F46", UseFlag: 1},
}

func main() {
	mux := http.NewServeMux()
	mux.Handle("/static/", http.FileServer(http.FS(frontend.Assets)))
	mux.HandleFunc("/", schedulePage)
	mux.HandleFunc("/nurse-schedule", schedulePage)
	mux.HandleFunc("/api/v1/notifications", notifications)
	mux.HandleFunc("/api/v1/notifications/stream", notificationStream)
	mux.HandleFunc("/api/v1/notifications/read-all", okResponse)
	mux.HandleFunc("/api/v1/notifications/", okResponse)
	mux.HandleFunc("/api/v1/projects/12/personnel/jizhen-paiban-list", shiftList)
	mux.HandleFunc("/api/v1/projects/12/personnel/pai-ban-by-date", scheduleData)
	mux.HandleFunc("/api/v1/projects/12/personnel/update-pai-ban-by-date", scheduleSave)
	log.Print("preview listening on http://127.0.0.1:8932")
	log.Fatal(http.ListenAndServe("127.0.0.1:8932", mux))
}

func schedulePage(w http.ResponseWriter, r *http.Request) {
	data := views.NurseSchedulePageData{
		User:        model.User{RealName: "林护士", EmployeeNo: "N1028"},
		UserInitial: "林",
		Projects:    []model.Project{{ID: 12, Name: "市中心医院急诊"}},
		ProjectID:   12,
		CanUpdate:   true,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := views.NurseSchedulePage(data).Render(r.Context(), w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func notifications(w http.ResponseWriter, r *http.Request) {
	rows := []map[string]any{
		{"notificationId": 1, "category": "CRITICAL_VALUE", "severity": "CRITICAL", "title": "检验危急值：血钾 2.3 mmol/L", "content": "抢救室 03 床 · 王海 · 请立即确认并处理", "occurredAt": time.Now().Add(-2 * time.Minute).Format("2006-01-02 15:04:05"), "read": false},
		{"notificationId": 2, "category": "CONSULTATION", "severity": "WARNING", "title": "心内科会诊已受理", "content": "留观区 12 床 · 预计 10 分钟内到达", "occurredAt": time.Now().Add(-12 * time.Minute).Format("2006-01-02 15:04:05"), "read": false},
		{"notificationId": 3, "category": "BED", "severity": "INFO", "title": "留观床位已释放", "content": "留观区 08 床现可分配", "occurredAt": time.Now().Add(-28 * time.Minute).Format("2006-01-02 15:04:05"), "read": false},
		{"notificationId": 4, "category": "EXAM_COMPLETED", "severity": "INFO", "title": "头颅 CT 检查完成", "content": "抢救室 06 床 · 图像和报告已回传", "occurredAt": time.Now().Add(-45 * time.Minute).Format("2006-01-02 15:04:05"), "read": false},
		{"notificationId": 5, "category": "PENDING_REVIEW", "severity": "WARNING", "title": "护理记录待审核", "content": "本班次还有 3 份护理记录未审核", "occurredAt": time.Now().Add(-70 * time.Minute).Format("2006-01-02 15:04:05"), "read": false},
	}
	if category := r.URL.Query().Get("category"); category != "" {
		filtered := make([]map[string]any, 0)
		for _, row := range rows {
			if row["category"] == category {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	writeJSON(w, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"rows": rows, "total": len(rows), "pageNum": 1, "pageSize": 30, "unreadTotal": 5, "criticalUnread": 1,
		"categoryCounts": map[string]int{"CRITICAL_VALUE": 1, "CONSULTATION": 1, "BED": 1, "EXAM_COMPLETED": 1, "PENDING_REVIEW": 1},
	}})
}

func notificationStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, ok := w.(http.Flusher)
	if !ok {
		return
	}
	_, _ = fmt.Fprint(w, "event: notification-summary\ndata: {\"unreadTotal\":5,\"criticalUnread\":1}\n\n")
	flusher.Flush()
	<-r.Context().Done()
}

func shiftList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"code": 200, "message": "success", "data": map[string]any{"rows": shifts, "total": len(shifts)}})
}

func scheduleData(w http.ResponseWriter, r *http.Request) {
	dates := strings.Split(r.URL.Query().Get("weekDate"), ",")
	names := []string{"林晓雯", "陈雨珊", "周明慧", "沈佳宁", "许婉清", "叶思远", "郑雅婷", "吴昕然", "蒋舒涵", "陆嘉怡", "唐雨菲", "方语桐"}
	levels := []string{"N4", "N3", "N3", "N2", "N2", "N1"}
	rows := make([]map[string]any, 0, len(names))
	for index, name := range names {
		paiban := map[string]any{}
		versions := map[string]int{}
		for day, date := range dates {
			versions[date] = 1
			if (index+day)%6 == 5 {
				paiban[date] = nil
			} else {
				paiban[date] = shifts[(index+day)%len(shifts)].BanciID
			}
		}
		rows = append(rows, map[string]any{"staffId": index + 1, "userId": index + 101, "empid": "N" + strconv.Itoa(1001+index), "empname": name, "cengji": levels[index%len(levels)], "gongling": fmt.Sprintf("%d 年", 2+index), "paiban": paiban, "versions": versions})
	}
	writeJSON(w, map[string]any{"code": 200, "message": "success", "data": map[string]any{"weekDates": dates, "rows": rows}})
}

func scheduleSave(w http.ResponseWriter, r *http.Request) {
	var payload map[string]any
	_ = json.NewDecoder(r.Body).Decode(&payload)
	writeJSON(w, map[string]any{"code": 200, "message": "success", "data": payload})
}

func okResponse(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"code": 200, "message": "success"})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}
