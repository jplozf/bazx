X TIME$
X DATE$
X PRINT USING
X RUN / GOTO / GOSUB "label:"
* INKEY$
X FRAC
X ASIN
X ACOS
X LN
X AUTO
X PAUSE
X VERSION$
X xeq Fn keys
X short Fn keys labels
* LCD display only
* autoexec
X POKE address, value
X PEEK address
X RESET


	"PI": true, "TIMER": true, "RND": true, "ABS": true, "INT": true, "SGN": true,
	"SQR": true, "SIN": true, "COS": true, "TAN": true, "ATN": true, "EXP": true,
	"LOG": true, "LEN": true, "ASC": true, "VAL": true, "CHR$": true, "STR$": true,
	"LEFT$": true, "RIGHT$": true, "MID$": true,
	

interpreter.go :

// programDir : dossier des programmes (SAVE / LOAD / FILES), indépendant
// du répertoire de lancement
var programDir = defaultProgramDir()

func defaultProgramDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".bazx", "programs")
	}
	return "programs"
}

X 16784 BG_R
X 16785 BG_G
X 16786 BG_B
X 16787 FG_R
X 16788 FG_G
X 16789 FG_B
* 16790 RUN_DELAY_LO
* 16791 RUN_DELAY_HI
* 16792 LCD_ONLY_FLAG
* 16793 KBD_BEEP_FLAG
* 16794 AUTO_OFF_FLAG
* 16795 AUTO_OFF_LO
* 16796 AUTO_OFF_HI
