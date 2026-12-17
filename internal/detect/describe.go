package detect

import "fmt"

// Summary is what a one-line description of a finding is written from.
type Summary struct {
	Kind     string
	Src, Dst string
	Port     string // the service port, without the protocol
	Bytes    uint64 // what the source sent
	Country  string // ISO 3166 code
	Org      string // owner of the remote address
}

// Describe writes the one line a person reads about a finding in a log or
// a SIEM, in English: a collector is indexed and searched in one language,
// and the translated wording is in the web UI. Every kind has its line
// here, so a new rule is described where it is written.
func Describe(s Summary) string {
	who := s.Src
	if who == "" {
		who = "an unknown source"
	}
	target := s.Dst
	if target != "" && s.Port != "" {
		target += ":" + s.Port
	}
	switch s.Kind {
	case KindScan:
		return fmt.Sprintf("%s scanned the network on port %s", who, s.Port)
	case KindPortScan:
		return fmt.Sprintf("%s probed many ports of %s", who, s.Dst)
	case KindBrute:
		return fmt.Sprintf("%s tried to log in to %s again and again", who, target)
	case KindLateral:
		if s.Dst == "" {
			// one finding covers every host reached on the port
			return fmt.Sprintf("%s reached other hosts on port %s, a service never offered there before", who, s.Port)
		}
		return fmt.Sprintf("%s reached %s, a service never offered there before", who, target)
	case KindExfil:
		return fmt.Sprintf("%s uploaded %s to %s, a destination it had not used before", who, sizeText(s.Bytes), s.Dst)
	case KindFlood:
		return fmt.Sprintf("%s was flooded with packets", s.Dst)
	case KindThreat:
		return fmt.Sprintf("%s communicated with %s, which is on a threat list", who, s.Dst)
	case KindGeo:
		return fmt.Sprintf("%s communicated with %s in %s, a country/region on the policy", who, s.Dst, s.Country)
	case KindFastScan:
		return fmt.Sprintf("%s reached many hosts on many ports within one minute", who)
	case KindBeacon:
		return fmt.Sprintf("%s contacted %s at a steady cadence", who, s.Dst)
	case KindChain:
		return fmt.Sprintf("%s was reached on an administration service and then reached other hosts the same way", who)
	case KindLLM:
		if s.Org != "" {
			return fmt.Sprintf("%s sent %s to a model API at %s (%s)", who, sizeText(s.Bytes), s.Dst, s.Org)
		}
		return fmt.Sprintf("%s sent %s to a model API at %s", who, sizeText(s.Bytes), s.Dst)
	case KindVolume:
		switch s.Port {
		case "max":
			return fmt.Sprintf("traffic of %s stayed above its ceiling", who)
		case "min":
			return fmt.Sprintf("traffic of %s stayed below its floor", who)
		case "surge":
			return fmt.Sprintf("traffic of %s is far above the same time last week", who)
		case "drop":
			return fmt.Sprintf("traffic of %s is far below the same time last week", who)
		}
		return fmt.Sprintf("traffic of %s is outside its limits", who)
	case KindVolumeOK:
		return fmt.Sprintf("traffic of %s is back within its %s limit", who, s.Port)
	case "test":
		return "test message from traffic66"
	}
	return fmt.Sprintf("%s: %s to %s", s.Kind, who, target)
}

func sizeText(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f kB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
