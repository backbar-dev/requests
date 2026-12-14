package web

import "github.com/backbar-dev/requests/internal/store"

var labels = map[string]string{
	"maintenance": "Maintenance", "administration": "Administration", "general": "General enquiry",
	"low": "Low", "normal": "Normal", "high": "High",
	"": "No specific resource", "dinghy": "Dinghy", "keelboat": "Keelboat", "rescue_boat": "Rescue boat",
	"clubroom": "Clubroom", "boat_shed": "Boat shed", "ramp": "Ramp",
	store.Submitted: "Submitted", store.InProgress: "In progress", store.Resolved: "Resolved", store.Closed: "Closed",
}

func label(key string) string { return labels[key] }
