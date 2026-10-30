//go:build linux

package xray

import (
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/client/xray/route"
	xcommon "github.com/xtls/xray-core/common"
)

type ipTable interface {
	// Add adds routes to the ip table.
	Add(options route.Opts) error
	// Delete deletes routes from the ip table.
	Delete(options route.Opts) error
}

type runnable interface {
	xcommon.Runnable
}
