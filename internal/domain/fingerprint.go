package domain

type FingerprintAlgorithm string

const (
	FingerprintSHA256 FingerprintAlgorithm = "sha256"
)

type Fingerprint struct {
	Algorithm FingerprintAlgorithm `json:"algorithm"`
	Checksum  string               `json:"checksum"`
	Size      int64                `json:"size"`
}

func (f Fingerprint) String() string {
	return string(f.Algorithm) + ":" + f.Checksum
}
