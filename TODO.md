X TIME$
X DATE$
X PRINT USING
X RUN / GOTO / GOSUB "label:"
X INKEY$
X FRAC
X ASIN
X ACOS
X LN
X AUTO
X PAUSE
X VERSION$
X xeq Fn keys
X short Fn keys labels
X LCD display only
* autoexec
X POKE address, value
X PEEK address
X RESET
X ANS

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

	case "HELP":
		for _, l := range []string{
			"RUN LIST NEW AUTO EDIT SAVE LOAD FILES CAT PRINT INPUT LET IF/THEN/ELSE",
			"ASC AT CHR$ RIGHT$ LEFT$ MID$ INKEY$ LEN VAL TIME$ DATE$ VERSION$",
			"GOTO GOSUB RETURN FOR NEXT DIM READ DATA RESTORE REM",
			"CLS BEEP DEFKEY PAUSE DELAY END STOP RANDOMIZE OFF PEEK POKE RESET ANS",
		} {
			bi.printFunc(l)
		}


X 16384 DISPLAY 80x5
X 16784 BG_R
X 16785 BG_G
X 16786 BG_B
X 16787 FG_R
X 16788 FG_G
X 16789 FG_B
X 16790 RUN_DELAY_LO
X 16791 RUN_DELAY_HI
X 16792 LCD_ONLY_FLAG
X 16793 ANS (8B)
X 16801 KBD_BEEP_FLAG
X 16802 AUTO_OFF_FLAG
X 16803 AUTO_OFF_LO
X 16804 AUTO_OFF_HI
