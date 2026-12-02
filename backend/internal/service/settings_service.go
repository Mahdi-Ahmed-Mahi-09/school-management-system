package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// SettingsService manages the school profile and the system settings.
type SettingsService struct {
	repo repository.SystemRepository
	now  func() time.Time
}

// NewSettingsService creates the settings service.
func NewSettingsService(repo repository.SystemRepository) *SettingsService {
	return &SettingsService{repo: repo, now: time.Now}
}

var settingGroups = []struct{ Key, Title, Description string }{
	{"general", "General", "Display preferences used across Classora."},
	{"attendance", "Attendance", "How attendance is presented. Attendance is always calculated as (Present + Late) ÷ (Present + Absent + Late); leave and unmarked days are left out."},
	{"routine", "Class routine", "Defaults for new class routines."},
	{"finance", "Financial display", "How Bangladeshi Taka amounts are displayed."},
	{"notifications", "Notifications", "In-app notifications (the only delivery channel)."},
	{"reports", "Reports", "Printed report layout."},
}

// SettingView is a setting with its effective value.
type SettingView struct {
	models.SettingDef
	Value     any              `json:"value"`
	IsDefault bool             `json:"is_default"`
	Version   int              `json:"version"`
	UpdatedBy *models.ActorRef `json:"updated_by"`
	UpdatedAt *time.Time       `json:"updated_at"`
}

// SettingGroupView is one settings section.
type SettingGroupView struct {
	Key         string        `json:"key"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Settings    []SettingView `json:"settings"`
}

// FixedRules are the rules shown read-only: they're part of the result,
// attendance and finance modules and can't be changed from settings.
type FixedRules struct {
	Currency          string             `json:"currency"`
	CurrencySymbol    string             `json:"currency_symbol"`
	DecimalPlaces     int                `json:"decimal_places"`
	Timezone          string             `json:"timezone"`
	GradeScale        []models.GradeBand `json:"grade_scale"`
	GPARule           string             `json:"gpa_rule"`
	AttendanceFormula string             `json:"attendance_formula"`
	NotificationRule  string             `json:"notification_channels"`
}

// SettingsView is the whole settings page.
type SettingsView struct {
	Groups  []SettingGroupView    `json:"groups"`
	Fixed   FixedRules            `json:"fixed"`
	Profile *models.SchoolProfile `json:"school_profile"`
}

// DisplaySettings are the values every signed-in role needs to show pages.
type DisplaySettings struct {
	Values map[string]any `json:"values"`
	School struct {
		Configured bool    `json:"configured"`
		Name       string  `json:"name"`
		Address    *string `json:"address"`
		Phone      *string `json:"phone"`
		Email      *string `json:"email"`
		Website    *string `json:"website"`
		HasLogo    bool    `json:"has_logo"`
	} `json:"school"`
}

func fixedRules() FixedRules {
	return FixedRules{Currency: "BDT", CurrencySymbol: "৳", DecimalPlaces: 2, Timezone: "Asia/Dhaka", GradeScale: models.GradeScale(),
		GPARule:           "If a student fails even one subject, the overall GPA is 0.00 and the overall grade F.",
		AttendanceFormula: "(Present + Late) ÷ (Present + Absent + Late) × 100. Leave and unmarked days are excluded; N/A when nothing is marked.",
		NotificationRule:  "In-app only. Classora doesn't send email, SMS or push notifications."}
}

// normalizeSetting validates v for def and returns the canonical value.
func normalizeSetting(def models.SettingDef, v any) (any, error) {
	bad := func(msg string) (any, error) { return nil, errors.New(msg) }
	switch def.Type {
	case models.SettingEnum:
		for _, o := range def.Options {
			if fmt.Sprint(o.Value) == fmt.Sprint(v) {
				return o.Value, nil
			}
		}
		return bad("Choose one of the listed options.")
	case models.SettingBool:
		b, ok := v.(bool)
		if !ok {
			return bad("Choose on or off.")
		}
		return b, nil
	case models.SettingInt:
		n, ok := toInt(v)
		if !ok || n < def.Min || n > def.Max {
			return bad(fmt.Sprintf("Enter a whole number from %d to %d.", def.Min, def.Max))
		}
		return n, nil
	case models.SettingText:
		s, ok := v.(string)
		if !ok {
			return bad("Enter text.")
		}
		s = validation.NormalizeText(s)
		errs := validation.Errors{}
		validation.Text(errs, "v", def.Label, s, def.MaxLength, false, false)
		if errs.Any() {
			return bad(errs["v"])
		}
		return s, nil
	case models.SettingDays:
		list, ok := v.([]any)
		if !ok {
			if ints, ok2 := v.([]int); ok2 {
				for _, i := range ints {
					list = append(list, i)
				}
			} else {
				return bad("Choose at least one day.")
			}
		}
		seen := map[int]bool{}
		out := []int{}
		for _, x := range list {
			n, ok := toInt(x)
			if !ok || n < 0 || n > 6 {
				return bad("Days are numbered 0 (Sunday) to 6 (Saturday).")
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
		if len(out) == 0 {
			return bad("Choose at least one day.")
		}
		sort.Ints(out)
		return out, nil
	}
	return bad("Unsupported setting.")
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case float64:
		if n != math.Trunc(n) || math.Abs(n) > 1e6 {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}

type effectiveSetting struct {
	value     any
	isDefault bool
	stored    *models.StoredSetting
}

func (s *SettingsService) effective(ctx context.Context) (map[string]effectiveSetting, error) {
	stored, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := map[string]effectiveSetting{}
	for _, d := range models.SettingDefs {
		e := effectiveSetting{value: d.Default, isDefault: true}
		if st, ok := stored[d.Key]; ok {
			st := st
			e.stored = &st
			if v, err := normalizeSetting(d, st.Value); err == nil && !d.Locked {
				e.value, e.isDefault = v, false
			}
		}
		out[d.Key] = e
	}
	return out, nil
}

// View returns every settings group, the fixed rules and the school profile.
func (s *SettingsService) View(ctx context.Context) (*SettingsView, error) {
	eff, err := s.effective(ctx)
	if err != nil {
		return nil, err
	}
	profile, err := s.repo.Profile(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	v := &SettingsView{Fixed: fixedRules(), Profile: profile, Groups: []SettingGroupView{}}
	for _, g := range settingGroups {
		gv := SettingGroupView{Key: g.Key, Title: g.Title, Description: g.Description, Settings: []SettingView{}}
		for _, d := range models.SettingDefs {
			if d.Group != g.Key {
				continue
			}
			e := eff[d.Key]
			sv := SettingView{SettingDef: d, Value: e.value, IsDefault: e.isDefault}
			if e.stored != nil {
				at := e.stored.UpdatedAt
				sv.Version, sv.UpdatedBy, sv.UpdatedAt = e.stored.Version, e.stored.UpdatedBy, &at
			}
			gv.Settings = append(gv.Settings, sv)
		}
		v.Groups = append(v.Groups, gv)
	}
	return v, nil
}

// Value returns one setting's effective value (the default on any error).
func (s *SettingsService) Value(ctx context.Context, key string) any {
	d, ok := models.SettingDefFor(key)
	if !ok {
		return nil
	}
	eff, err := s.effective(ctx)
	if err != nil {
		return d.Default
	}
	return eff[key].value
}

// Display returns the public display settings and school identity.
func (s *SettingsService) Display(ctx context.Context) (*DisplaySettings, error) {
	eff, err := s.effective(ctx)
	if err != nil {
		return nil, err
	}
	out := &DisplaySettings{Values: map[string]any{}}
	for _, d := range models.SettingDefs {
		if d.Public {
			out.Values[d.Key] = eff[d.Key].value
		}
	}
	p, err := s.repo.Profile(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out.School.Configured, out.School.Name, out.School.HasLogo = p.Configured, p.SchoolName, p.HasLogo
	out.School.Address, out.School.Phone, out.School.Email, out.School.Website = p.Address, p.Phone, p.Email, p.Website
	return out, nil
}

// UpdateSettingsInput is the body of PUT /admin/settings.
type UpdateSettingsInput struct {
	Values map[string]any `json:"values"`
	Reason string         `json:"reason"`
}

// UpdateSettingsResult reports what changed.
type UpdateSettingsResult struct {
	Changed  []string      `json:"changed"`
	Settings *SettingsView `json:"settings"`
}

// Update validates and saves settings. Unchanged values are ignored; every
// change is recorded with its previous value in the settings history.
func (s *SettingsService) Update(ctx context.Context, actor *models.User, in UpdateSettingsInput) (*UpdateSettingsResult, error) {
	errs := validation.Errors{}
	if len(in.Values) == 0 {
		errs.Add("values", "Nothing to save.")
	}
	reason := validation.NormalizeText(in.Reason)
	validation.Text(errs, "reason", "Reason", reason, 300, false, true)
	eff, err := s.effective(ctx)
	if err != nil {
		return nil, err
	}
	writes := []repository.SettingWrite{}
	labels := []string{}
	keys := make([]string, 0, len(in.Values))
	for k := range in.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		d, ok := models.SettingDefFor(k)
		field := "values." + k
		if !ok {
			errs.Add(field, "This setting doesn't exist.")
			continue
		}
		v, err := normalizeSetting(d, in.Values[k])
		if err != nil {
			errs.Add(field, err.Error())
			continue
		}
		cur := eff[k]
		if fmt.Sprint(cur.value) == fmt.Sprint(v) {
			continue
		}
		if d.Locked {
			errs.Add(field, d.Label+" can't be changed.")
			continue
		}
		w := repository.SettingWrite{Key: k, Value: v}
		if !cur.isDefault {
			w.Previous = cur.value
		}
		if cur.stored != nil {
			w.ExpectVersion = cur.stored.Version
		}
		writes = append(writes, w)
		labels = append(labels, d.Label)
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	res := &UpdateSettingsResult{Changed: []string{}}
	if len(writes) > 0 {
		var r *string
		if reason != "" {
			r = &reason
		}
		summary := "Updated settings: " + strings.Join(labels, ", ")
		if err := s.repo.SaveSettings(ctx, writes, actor.ID, r, summary); err != nil {
			if errors.Is(err, repository.ErrSettingsConflict) {
				return nil, apperror.Conflict("VERSION_CONFLICT", "Settings were changed by someone else. Reload and try again.", nil)
			}
			return nil, apperror.Internal(err)
		}
		for _, w := range writes {
			res.Changed = append(res.Changed, w.Key)
		}
	}
	v, err := s.View(ctx)
	if err != nil {
		return nil, err
	}
	res.Settings = v
	return res, nil
}

// SettingChangeList is a page of the settings history.
type SettingChangeList struct {
	Changes        []models.SettingChange
	Total          int
	Page, PageSize int
}

// Changes lists the settings history (optionally of one key).
func (s *SettingsService) Changes(ctx context.Context, key string, page, size int) (*SettingChangeList, error) {
	key = strings.TrimSpace(key)
	if key != "" {
		if _, ok := models.SettingDefFor(key); !ok {
			return nil, apperror.Validation(map[string]string{"key": "This setting doesn't exist."})
		}
	}
	page, size = normalizePaging(page, size)
	list, total, err := s.repo.SettingChanges(ctx, key, page, size)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	for i := range list {
		if d, ok := models.SettingDefFor(list[i].Key); ok {
			list[i].Label = d.Label
		}
	}
	return &SettingChangeList{Changes: list, Total: total, Page: page, PageSize: size}, nil
}

// ---- school profile ----

// SchoolProfileInput is the body of PUT /admin/settings/school-profile.
type SchoolProfileInput struct {
	SchoolName      string `json:"school_name"`
	SchoolCode      string `json:"school_code"`
	Address         string `json:"address"`
	Phone           string `json:"phone"`
	Email           string `json:"email"`
	Website         string `json:"website"`
	EstablishedYear *int   `json:"established_year"`
	PrincipalName   string `json:"principal_name"`
	Version         int    `json:"version"`
}

var schoolCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/_-]{0,29}$`)

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Profile returns the school profile.
func (s *SettingsService) Profile(ctx context.Context) (*models.SchoolProfile, error) {
	p, err := s.repo.Profile(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return p, nil
}

// SaveProfile validates and saves the school information.
func (s *SettingsService) SaveProfile(ctx context.Context, actor *models.User, in SchoolProfileInput) (*models.SchoolProfile, error) {
	errs := validation.Errors{}
	name := validation.NormalizeName(in.SchoolName)
	validation.Text(errs, "school_name", "School name", name, 150, true, false)
	code := strings.TrimSpace(in.SchoolCode)
	if code != "" && !schoolCodePattern.MatchString(code) {
		errs.Add("school_code", "Use up to 30 letters, numbers, dashes, slashes or underscores.")
	}
	address := validation.NormalizeText(in.Address)
	validation.Text(errs, "address", "Address", address, 300, false, true)
	phone := strings.TrimSpace(in.Phone)
	validation.Phone(errs, "phone", phone)
	email := validation.NormalizeEmail(in.Email)
	if email != "" {
		validation.Email(errs, "email", email)
	}
	website := strings.TrimSpace(in.Website)
	if website != "" {
		u, err := url.Parse(website)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(website) > 200 || strings.ContainsAny(website, " <>\"") {
			errs.Add("website", "Enter a full web address starting with http:// or https://.")
		}
	}
	if in.EstablishedYear != nil && (*in.EstablishedYear < 1800 || *in.EstablishedYear > s.now().Year()) {
		errs.Add("established_year", fmt.Sprintf("Enter a year from 1800 to %d.", s.now().Year()))
	}
	principal := validation.NormalizeName(in.PrincipalName)
	if principal != "" {
		validation.PersonName(errs, "principal_name", "Principal's name", principal, 120)
	}
	if in.Version < 0 {
		errs.Add("version", "Invalid version.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	cur, err := s.repo.Profile(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	w := repository.ProfileWrite{SchoolName: name, SchoolCode: optionalString(code), Address: optionalString(address), Phone: optionalString(phone),
		Email: optionalString(email), Website: optionalString(website), EstablishedYear: in.EstablishedYear, PrincipalName: optionalString(principal)}
	diff := func(field string, a, b *string) {
		if (a == nil) != (b == nil) || (a != nil && *a != *b) {
			w.Changed = append(w.Changed, field)
		}
	}
	n := &name
	if cur.Configured {
		diff("school_name", &cur.SchoolName, n)
	} else {
		w.Changed = append(w.Changed, "school_name")
	}
	diff("school_code", cur.SchoolCode, w.SchoolCode)
	diff("address", cur.Address, w.Address)
	diff("phone", cur.Phone, w.Phone)
	diff("email", cur.Email, w.Email)
	diff("website", cur.Website, w.Website)
	diff("principal_name", cur.PrincipalName, w.PrincipalName)
	if (cur.EstablishedYear == nil) != (in.EstablishedYear == nil) || (cur.EstablishedYear != nil && *cur.EstablishedYear != *in.EstablishedYear) {
		w.Changed = append(w.Changed, "established_year")
	}
	if cur.Configured && len(w.Changed) == 0 {
		return cur, nil
	}
	p, err := s.repo.SaveProfile(ctx, w, in.Version, actor.ID)
	if errors.Is(err, repository.ErrProfileConflict) {
		return nil, apperror.Conflict("VERSION_CONFLICT", "The school information was changed by someone else. Reload and try again.", nil)
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return p, nil
}

// Logo returns the school logo.
func (s *SettingsService) Logo(ctx context.Context) ([]byte, string, time.Time, error) {
	data, ct, at, err := s.repo.Logo(ctx)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, "", time.Time{}, apperror.NotFound("No school logo has been uploaded.")
	}
	if err != nil {
		return nil, "", time.Time{}, apperror.Internal(err)
	}
	return data, ct, at, nil
}

// SetLogo validates (type sniffed from the bytes, at most 1 MB) and stores
// the logo; nil data removes it.
func (s *SettingsService) SetLogo(ctx context.Context, actor *models.User, data []byte) error {
	ct := ""
	if data != nil {
		var err error
		if ct, err = validatePhoto(data); err != nil {
			var ae *apperror.Error
			if errors.As(err, &ae) {
				return apperror.Validation(map[string]string{"logo": strings.ReplaceAll(ae.Details["photo"], "Photo", "Logo")})
			}
			return err
		}
	}
	err := s.repo.SetLogo(ctx, data, ct, actor.ID)
	if errors.Is(err, repository.ErrProfileMissing) {
		return apperror.Conflict("SCHOOL_PROFILE_MISSING", "Save the school information before adding a logo.", nil)
	}
	if err != nil {
		return apperror.Internal(err)
	}
	return nil
}
