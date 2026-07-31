package glow

// Theme selects a development presentation style.
// Themes affect formatting only; logging behavior is unchanged.
type Theme int

// Built-in development themes.
const (
	// ThemeDefault is NestJS-inspired: service, PID, timestamp, level, context, message.
	ThemeDefault Theme = iota
	// ThemeMinimal shows time-of-day, level, and message.
	ThemeMinimal
	// ThemeCompact shows a one-letter level and the message.
	ThemeCompact
	// ThemeClassic shows an uppercase level and the message.
	ThemeClassic
)

const (
	themeNameDefault = "default"
	themeNameMinimal = "minimal"
	themeNameCompact = "compact"
	themeNameClassic = "classic"
)

// String returns the theme name.
func (theme Theme) String() string {
	switch theme {
	case ThemeDefault:
		return themeNameDefault
	case ThemeMinimal:
		return themeNameMinimal
	case ThemeCompact:
		return themeNameCompact
	case ThemeClassic:
		return themeNameClassic
	default:
		return themeNameDefault
	}
}
