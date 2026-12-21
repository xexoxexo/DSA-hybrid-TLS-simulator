package crypto

import (
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
)

const (
	MLDSA65PublicKeyBytes = 1952
	MLDSA65SignatureBytes = 3309
	X509MetadataOverhead  = 250
)

type HandshakeProfile struct {
	Name             string
	ClientHelloBytes int
	ServerHelloBytes int
}

func GenerateClassicX25519() (HandshakeProfile, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return HandshakeProfile{}, err
	}
	pubLen := len(priv.PublicKey().Bytes())

	return HandshakeProfile{
		Name:             "Classic TLS 1.3 (X25519 + ECDSA)",
		ClientHelloBytes: 220 + pubLen,
		ServerHelloBytes: 150 + pubLen + 1400,
	}, nil
}

func GenerateHybridX25519MLKEM768() (HandshakeProfile, error) {
	xPriv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return HandshakeProfile{}, err
	}
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		return HandshakeProfile{}, err
	}

	clientKeyShare := len(xPriv.PublicKey().Bytes()) + len(dk.EncapsulationKey().Bytes())

	_, ct := dk.EncapsulationKey().Encapsulate()
	serverKeyShare := len(xPriv.PublicKey().Bytes()) + len(ct)

	return HandshakeProfile{
		Name:             "Hybrid PQC (X25519MLKEM768 + ECDSA)",
		ClientHelloBytes: 220 + clientKeyShare,
		ServerHelloBytes: 150 + serverKeyShare + 1400,
	}, nil
}

func GeneratePurePQC() (HandshakeProfile, error) {
	dk, err := mlkem.GenerateKey1024()
	if err != nil {
		return HandshakeProfile{}, err
	}

	clientKeyShare := len(dk.EncapsulationKey().Bytes())

	_, ct := dk.EncapsulationKey().Encapsulate()
	serverKeyShare := len(ct)

	singleMLDSACert := MLDSA65PublicKeyBytes + MLDSA65SignatureBytes + X509MetadataOverhead
	certChainBytes := singleMLDSACert * 2
	certVerifyBytes := MLDSA65SignatureBytes

	return HandshakeProfile{
		Name:             "Pure PQC (ML-KEM-1024 + ML-DSA-65)",
		ClientHelloBytes: 220 + clientKeyShare,
		ServerHelloBytes: 150 + serverKeyShare + certChainBytes + certVerifyBytes,
	}, nil
}

func GeneratePurePQCCompressed() (HandshakeProfile, error) {
	dk, err := mlkem.GenerateKey1024()
	if err != nil {
		return HandshakeProfile{}, err
	}

	clientKeyShare := len(dk.EncapsulationKey().Bytes())

	_, ct := dk.EncapsulationKey().Encapsulate()
	serverKeyShare := len(ct)

	compressedLeafCert := MLDSA65PublicKeyBytes + MLDSA65SignatureBytes + (X509MetadataOverhead / 2)
	certVerifyBytes := MLDSA65SignatureBytes + 8

	return HandshakeProfile{
		Name:             "Pure PQC + RFC 8879 Cert Compression",
		ClientHelloBytes: 220 + clientKeyShare,
		ServerHelloBytes: 150 + serverKeyShare + compressedLeafCert + certVerifyBytes,
	}, nil
}
