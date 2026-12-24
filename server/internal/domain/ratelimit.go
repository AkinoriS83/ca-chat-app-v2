package domain

import "time"

// RateLimit は、頻度の上限。「Window の間に、Max 回まで」を表す(RL-D5)。
type RateLimit struct {
	Name   string // 記録に書く、上限の名前
	Max    int
	Window time.Duration
}

// RateKey は、数える単位。上限と、送信元、連絡先、利用者のいずれかの組である。
type RateKey struct {
	Limit RateLimit
	Unit  string
}

// 上限の値(仕様「値」)。どの操作に、どの順で当てるかは、ユースケースが決める。
var (
	LimitRegistrationRequestPerContact  = RateLimit{Name: "registration_request_per_contact", Max: 5, Window: 24 * time.Hour}
	LimitRegistrationRequestPerSource   = RateLimit{Name: "registration_request_per_source", Max: 20, Window: time.Hour}
	LimitRegistrationCompletePerSource  = RateLimit{Name: "registration_complete_per_source", Max: 30, Window: time.Hour}
	LimitLoginFailurePerContact         = RateLimit{Name: "login_failure_per_contact", Max: 10, Window: 15 * time.Minute}
	LimitLoginFailurePerSource          = RateLimit{Name: "login_failure_per_source", Max: 30, Window: 15 * time.Minute}
	LimitPartnerLookupPerUser           = RateLimit{Name: "partner_lookup_per_user", Max: 30, Window: time.Hour}
	LimitSendPerUser                    = RateLimit{Name: "send_per_user", Max: 60, Window: time.Minute}
	LimitSecretResetRequestPerContact   = RateLimit{Name: "secret_reset_request_per_contact", Max: 5, Window: 24 * time.Hour}
	LimitSecretResetRequestPerSource    = RateLimit{Name: "secret_reset_request_per_source", Max: 20, Window: time.Hour}
	LimitSecretChangeFailurePerUser     = RateLimit{Name: "secret_change_failure_per_user", Max: 10, Window: 15 * time.Minute}
	LimitContactChangeRequestPerUser    = RateLimit{Name: "contact_change_request_per_user", Max: 5, Window: time.Hour}
	LimitContactChangeRequestPerContact = RateLimit{Name: "contact_change_request_per_contact", Max: 5, Window: 24 * time.Hour}
	LimitProfileEditPerUser             = RateLimit{Name: "profile_edit_per_user", Max: 10, Window: time.Hour}
)
