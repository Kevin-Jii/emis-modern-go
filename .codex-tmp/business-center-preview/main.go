package main

import (
	"fmt"
	"io/fs"
	"net/http"

	"emis-unified-go/frontend"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/model"
)

func main() {
	assets, _ := fs.Sub(frontend.Assets, "static")
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(assets))))
	http.HandleFunc("/api/v1/projects/108/application-center/applications", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","data":[{"applicationId":1,"projectId":108,"applicationKey":"emergency-clinical","name":"急诊诊疗","shortName":"急诊","description":"急诊诊疗业务入口","iconKey":"first-aid-kit","color":"#38D9E8","softColor":"#12333D","orderNum":10,"enabled":true,"defaultPath":"/doctor/orders","version":2,"menus":[{"menuId":11,"projectId":108,"applicationId":1,"nodeType":"DIRECTORY","menuKey":"clinical","title":"诊疗工作台","path":"","componentKey":"","iconKey":"stethoscope","groupName":"","permissionModule":"","permissionMask":0,"orderNum":10,"enabled":true,"navigationVisible":true,"patientContextRequired":false,"version":1,"buttonPermissions":[]},{"menuId":12,"projectId":108,"applicationId":1,"parentMenuId":11,"nodeType":"PAGE","menuKey":"doctor-orders","title":"医生工作站","path":"/doctor/orders","componentKey":"doctor-workstation","iconKey":"first-aid-kit","groupName":"诊疗工作台","permissionModule":"DOCTOR_ORDER","permissionMask":15,"orderNum":20,"enabled":true,"navigationVisible":true,"patientContextRequired":true,"version":3,"buttonPermissions":[]},{"menuId":13,"projectId":108,"applicationId":1,"parentMenuId":11,"nodeType":"PAGE","menuKey":"triage-room","title":"分诊工作台","path":"/triage-room","componentKey":"triage-room","iconKey":"activity","groupName":"诊疗工作台","permissionModule":"TRIAGE_ROOM","permissionMask":7,"orderNum":30,"enabled":true,"navigationVisible":true,"patientContextRequired":false,"version":1,"buttonPermissions":[]}]},{"applicationId":2,"projectId":108,"applicationKey":"nursing","name":"护理工作站","shortName":"护理","description":"护理业务入口","iconKey":"user-filled","color":"#A78BFA","softColor":"#2A2147","orderNum":20,"enabled":false,"defaultPath":"/nurse/patients","version":1,"menus":[{"menuId":21,"projectId":108,"applicationId":2,"nodeType":"PAGE","menuKey":"nurse-patients","title":"患者列表","path":"/nurse/patients","componentKey":"nurse-patients","iconKey":"users","groupName":"护理业务","permissionModule":"NURSE_WORKSTATION","permissionMask":7,"orderNum":10,"enabled":true,"navigationVisible":true,"patientContextRequired":false,"version":1,"buttonPermissions":[]}]}]}`)
	})
	http.HandleFunc("/project-applications", func(w http.ResponseWriter, r *http.Request) {
		data := views.ApplicationSettingsPageData{
			User:        model.User{ID: 1, RealName: "系统管理员"},
			UserInitial: "系",
			Project:     model.Project{ID: 108, Code: "PRJ-20260816", Name: "新建急诊项目"},
			Permissions: views.ResourcePermissions{Read: true, Create: true, Update: true, Delete: true},
		}
		_ = views.ApplicationSettingsPage(data).Render(r.Context(), w)
	})
	_ = http.ListenAndServe("127.0.0.1:8935", nil)
}
