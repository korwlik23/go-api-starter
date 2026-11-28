package app

import (
	"github.com/korwlik23/go-api-starter/internal/platform/config"
	platformcrypto "github.com/korwlik23/go-api-starter/internal/platform/crypto"
)

// Identity security: token codecs, keyrings, password hashing and rate limits built from config.
type identitySecurity struct {
	sessionTokens    *platformcrypto.TokenCodec
	csrfTokens       *platformcrypto.TokenCodec
	passwords        *platformcrypto.PasswordHasher
	attemptSubject   *platformcrypto.Fingerprinter
	attemptIP        *platformcrypto.Fingerprinter
	totpCipher       *platformcrypto.EnvelopeCipher
	recoveryTokens   *platformcrypto.BoundTokenCodec
	recoveryDelivery *platformcrypto.EnvelopeCipher
	recoveryCodes    *platformcrypto.RecoveryCodeCodec
	dummyHash        string
}

func newIdentitySecurity(cfg config.Config) (identitySecurity, error) {
	sessionTokens, err := platformcrypto.NewTokenCodec(
		[]byte(cfg.Session.TokenPepper),
		"identity.session.v1",
	)
	if err != nil {
		return identitySecurity{}, err
	}
	csrfTokens, err := platformcrypto.NewTokenCodec(
		[]byte(cfg.Session.CSRFTokenPepper),
		"identity.csrf.v1",
	)
	if err != nil {
		return identitySecurity{}, err
	}
	passwords, err := platformcrypto.NewPasswordHasher(defaultPasswordPolicy())
	if err != nil {
		return identitySecurity{}, err
	}
	dummyHash, err := passwords.Hash("constant-time-dummy-password")
	if err != nil {
		return identitySecurity{}, err
	}
	attemptSubject, err := platformcrypto.NewFingerprinter(
		[]byte(cfg.Authentication.AttemptFingerprintKey),
		"identity.auth-attempt.subject.v1",
	)
	if err != nil {
		return identitySecurity{}, err
	}
	attemptIP, err := platformcrypto.NewFingerprinter(
		[]byte(cfg.Authentication.AttemptFingerprintKey),
		"identity.auth-attempt.ip.v1",
	)
	if err != nil {
		return identitySecurity{}, err
	}
	totpKeys, err := config.ParseTOTPKeyring(
		cfg.Session.TOTPActiveKeyVersion,
		cfg.Session.TOTPEncryptionKeys,
	)
	if err != nil {
		return identitySecurity{}, err
	}
	totpCipher, err := platformcrypto.NewEnvelopeCipher(totpKeys)
	if err != nil {
		return identitySecurity{}, err
	}
	recoveryTokenKeys, err := config.ParseRecoveryTokenKeyring(
		cfg.Authentication.Recovery.TokenActiveKeyVersion,
		cfg.Authentication.Recovery.TokenHMACKeys,
	)
	if err != nil {
		return identitySecurity{}, err
	}
	recoveryTokens, err := platformcrypto.NewBoundTokenCodec(recoveryTokenKeys)
	if err != nil {
		return identitySecurity{}, err
	}
	recoveryDeliveryKeys, err := config.ParseRecoveryDeliveryKeyring(
		cfg.Authentication.Recovery.DeliveryActiveKeyVersion,
		cfg.Authentication.Recovery.DeliveryEncryptionKeys,
	)
	if err != nil {
		return identitySecurity{}, err
	}
	recoveryDelivery, err := platformcrypto.NewEnvelopeCipher(recoveryDeliveryKeys)
	if err != nil {
		return identitySecurity{}, err
	}
	recoveryCodeKeys, err := config.ParseRecoveryCodeKeyring(
		cfg.Authentication.Recovery.CodeActiveKeyVersion,
		cfg.Authentication.Recovery.CodeHMACKeys,
	)
	if err != nil {
		return identitySecurity{}, err
	}
	recoveryCodes, err := platformcrypto.NewRecoveryCodeCodec(recoveryCodeKeys)
	if err != nil {
		return identitySecurity{}, err
	}
	return identitySecurity{
		sessionTokens: sessionTokens, csrfTokens: csrfTokens,
		passwords: passwords, attemptSubject: attemptSubject,
		attemptIP: attemptIP, totpCipher: totpCipher,
		recoveryTokens: recoveryTokens, recoveryDelivery: recoveryDelivery,
		recoveryCodes: recoveryCodes, dummyHash: dummyHash,
	}, nil
}
