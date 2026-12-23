package driver

import (
	"strings"
	"time"
)

type serviceDef struct{ unit, label string }

// The Enterprise engine and its dashboard service have different identifiers.
func WebService(engine string) string {
	switch engine {
	case "litespeed":
		return "lsws"
	case "openlitespeed":
		return "openlitespeed"
	default:
		return "nginx"
	}
}

func unselected(unit, engine string) bool {
	return (unit == "nginx" || unit == "openlitespeed" || unit == "lsws") && unit != WebService(engine)
}

func canRestart(installed []serviceDef, name, engine string) bool {
	for _, svc := range installed {
		if svc.unit == name {
			return !unselected(name, engine)
		}
	}
	return false
}

func serviceInfo(svc serviceDef, status, engine string) ServiceInfo {
	return ServiceInfo{Name: svc.unit, Label: svc.label, Active: status == "active", Status: status, Unselected: unselected(svc.unit, engine)}
}

func runningStatus(active bool) string {
	if active {
		return "active"
	}
	return "inactive"
}

func unitStatus(unit string) string {
	// is-active returns a non-zero exit code for stopped units. Never present
	// diagnostic output from systemctl as a state.
	out, _ := runCmd(3*time.Second, "systemctl", "is-active", unit)
	switch state := strings.TrimSpace(out); state {
	case "active", "inactive", "failed", "activating", "deactivating", "reloading", "maintenance", "refreshing":
		return state
	default:
		return "unknown"
	}
}
