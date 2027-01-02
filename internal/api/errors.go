package api

import (
	"errors"
	"net/http"

	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/bot"
	"github.com/kazempour-dev/rozaneh/internal/cdn"
	"github.com/kazempour-dev/rozaneh/internal/code"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/handout"
	"github.com/kazempour-dev/rozaneh/internal/importer"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/store"
	"github.com/kazempour-dev/rozaneh/internal/telegram"
)

// known gives every expected error a code, for which the panel has a text in both languages.
var known = []struct {
	err    error
	status int
	code   string
}{
	{core.ErrServices, http.StatusBadGateway, "services"},
	{auth.ErrWrong, http.StatusUnauthorized, "wrongLogin"},
	{auth.ErrTooMany, http.StatusTooManyRequests, "tooMany"},
	{auth.ErrSignedOut, http.StatusUnauthorized, "signedOut"},
	{auth.ErrNoPasskeys, http.StatusConflict, "noPasskeys"},
	{auth.ErrPassword, http.StatusUnprocessableEntity, "weakPassword"},
	{auth.ErrUsername, http.StatusUnprocessableEntity, "adminName"},
	{errForeign, http.StatusForbidden, "foreign"},
	{errScope, http.StatusForbidden, "scope"},
	{errMissing, http.StatusNotFound, "missing"},
	{errRunning, http.StatusConflict, "running"},
	{store.ErrNotFound, http.StatusNotFound, "missing"},
	{model.ErrNickname, http.StatusUnprocessableEntity, "nickname"},
	{model.ErrQuota, http.StatusUnprocessableEntity, "quota"},
	{model.ErrDevices, http.StatusUnprocessableEntity, "devices"},
	{model.ErrPeriod, http.StatusUnprocessableEntity, "period"},
	{model.ErrService, http.StatusUnprocessableEntity, "service"},
	{model.ErrDays, http.StatusUnprocessableEntity, "days"},
	{core.ErrBatch, http.StatusUnprocessableEntity, "batch"},
	{core.ErrPlans, http.StatusUnprocessableEntity, "plans"},
	{core.ErrAlreadySetUp, http.StatusConflict, "alreadySetUp"},
	{core.ErrPort, http.StatusUnprocessableEntity, "port"},
	{core.ErrTarget, http.StatusUnprocessableEntity, "target"},
	{core.ErrName, http.StatusUnprocessableEntity, "name"},
	{core.ErrWebsite, http.StatusUnprocessableEntity, "website"},
	{core.ErrOwnNone, http.StatusUnprocessableEntity, "ownNone"},
	{xray.ErrOwn, http.StatusUnprocessableEntity, "own"},
	{core.ErrUsername, http.StatusUnprocessableEntity, "username"},
	{core.ErrPassword, http.StatusUnprocessableEntity, "userPassword"},
	{core.ErrTaken, http.StatusConflict, "taken"},
	{core.ErrTunnels, http.StatusUnprocessableEntity, "tunnels"},
	{core.ErrNoTarget, http.StatusBadGateway, "noTarget"},
	{core.ErrFilter, http.StatusUnprocessableEntity, "filter"},
	{core.ErrWeights, http.StatusUnprocessableEntity, "weights"},
	{core.ErrNotHidden, http.StatusConflict, "notHidden"},
	{core.ErrNeedsDomain, http.StatusConflict, "needsDomain"},
	{core.ErrDomain, http.StatusUnprocessableEntity, "domain"},
	{core.ErrDNSDomain, http.StatusUnprocessableEntity, "dnsDomain"},
	{core.ErrRoute, http.StatusBadGateway, "route"},
	{core.ErrRanges, http.StatusUnprocessableEntity, "ranges"},
	{telegram.ErrToken, http.StatusUnprocessableEntity, "botToken"},
	{telegram.ErrConflict, http.StatusConflict, "botConflict"},
	{telegram.ErrUnreachable, http.StatusBadGateway, "botUnreachable"},
	{bot.ErrOff, http.StatusConflict, "botOff"},
	{core.ErrOldEdge, http.StatusConflict, "oldEdge"},
	{core.ErrBundle, http.StatusConflict, "bundle"},
	{core.ErrAction, http.StatusUnprocessableEntity, "action"},
	{core.ErrNoUndo, http.StatusConflict, "noUndo"},
	{core.ErrEdgeName, http.StatusUnprocessableEntity, "edgeName"},
	{core.ErrCertificate, http.StatusBadGateway, "certificate"},
	{cdn.ErrToken, http.StatusUnprocessableEntity, "cloudflareToken"},
	{cdn.ErrZone, http.StatusUnprocessableEntity, "cloudflareZone"},
	{code.ErrFormat, http.StatusUnprocessableEntity, "codeFormat"},
	{code.ErrVersion, http.StatusUnprocessableEntity, "codeVersion"},
	{code.ErrChecksum, http.StatusUnprocessableEntity, "codeChecksum"},
	{handout.ErrArch, http.StatusUnprocessableEntity, "arch"},
	{edge.ErrCode, http.StatusForbidden, "codeUsed"},
	{edge.ErrAway, http.StatusConflict, "edgeAway"},
	{backup.ErrPassword, http.StatusUnprocessableEntity, "backupPassword"},
	{backup.ErrShort, http.StatusUnprocessableEntity, "backupShort"},
	{backup.ErrDamaged, http.StatusUnprocessableEntity, "backupDamaged"},
	{importer.ErrFile, http.StatusUnprocessableEntity, "importFile"},
	{release.ErrSignature, http.StatusBadGateway, "signature"},
	{release.ErrChecksum, http.StatusBadGateway, "checksum"},
	{release.ErrOlder, http.StatusConflict, "older"},
	{release.ErrNoPrevious, http.StatusConflict, "noPrevious"},
	{release.ErrSpace, http.StatusInsufficientStorage, "space"},
	{release.ErrVersion, http.StatusUnprocessableEntity, "version"},
}

// Codes lists all codes that the panel must be able to explain.
func Codes() []string {
	codes := []string{"input", "internal"}
	for _, k := range known {
		codes = append(codes, k.code)
	}
	return codes
}

func explain(err error) *Problem {
	if p, ok := errors.AsType[*Problem](err); ok {
		return p
	}
	for _, k := range known {
		if errors.Is(err, k.err) {
			return &Problem{Status: k.status, Code: k.code, Detail: err.Error()}
		}
	}
	return &Problem{Status: http.StatusInternalServerError, Code: "internal", Detail: err.Error()}
}
