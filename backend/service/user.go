package service

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"
	"gorm.io/gorm"
)

type UserService struct {
}

var ErrSetupAlreadyComplete = errors.New("panel setup is already complete")

func (s *UserService) NeedsSetup() (bool, error) {
	db := database.GetDB()
	var count int64
	if err := db.Model(&model.User{}).Limit(1).Count(&count).Error; err != nil {
		return false, err
	}
	return count == 0, nil
}

func (s *UserService) InitializeAdmin(username string, password string) (string, error) {
	return s.InitializePanel(username, password, "password", "")
}
func (s *UserService) InitializeSSHAdmin(username string) (string, error) {
	return s.InitializePanel(username, "", "ssh", "")
}
func (s *UserService) InitializePanel(username, password, authMode, profile string) (string, error) {
	username = strings.TrimSpace(username)
	usernameLength := utf8.RuneCountInString(username)
	if usernameLength < 3 || usernameLength > 64 || strings.IndexFunc(username, unicode.IsControl) >= 0 {
		return "", common.NewError("username must contain 3 to 64 valid characters")
	}
	hashedPass := util.SSHOnlyPassword
	switch authMode {
	case "ssh":
		if password != "" {
			return "", common.NewError("SSH-only setup does not accept a password")
		}
	case "", "password":
		if utf8.RuneCountInString(password) < 8 {
			return "", common.NewError("password must contain at least 8 characters")
		}
		var err error
		hashedPass, err = util.HashPassword(password)
		if err != nil {
			return "", err
		}
	default:
		return "", common.NewError("unsupported administrator login mode")
	}
	if profile != "" {
		if err := validateControllerProfile(profile); err != nil {
			return "", err
		}
	}

	// A single conditional INSERT makes first-run initialization atomic. Two
	// concurrent setup submissions cannot replace or create a second admin.
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`INSERT INTO users (username, password, last_logins)
			SELECT ?, ?, '' WHERE NOT EXISTS (SELECT 1 FROM users LIMIT 1)`, username, hashedPass)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSetupAlreadyComplete
		}
		if profile == "" {
			return nil
		}
		return storeControllerProfile(tx, profile, profile)
	})
	if err != nil {
		return "", err
	}
	if profile != "" {
		(&SettingService{}).CloseAgentAddressPairing()
		invalidateHostRequirementsCache()
	}
	return username, nil
}

func (s *UserService) GetFirstUser() (*model.User, error) {
	db := database.GetDB()

	user := &model.User{}
	err := db.Model(model.User{}).
		First(user).
		Error
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (s *UserService) UpdateFirstUser(username string, password string) error {
	if username == "" {
		return common.NewError("username can not be empty")
	} else if password == "" {
		return common.NewError("password can not be empty")
	}
	hashedPass, err := util.HashPassword(password)
	if err != nil {
		return err
	}
	db := database.GetDB()
	user := &model.User{}
	err = db.Model(model.User{}).First(user).Error
	if database.IsNotFound(err) {
		user.Username = username
		user.Password = hashedPass
		return db.Model(model.User{}).Create(user).Error
	} else if err != nil {
		return err
	}
	user.Username = username
	user.Password = hashedPass
	return db.Save(user).Error
}

func (s *UserService) Login(username string, password string, remoteIP string) (string, error) {
	user := s.CheckUser(username, password, remoteIP)
	if user == nil {
		return "", common.NewError("wrong user or password! IP: ", remoteIP)
	}
	return user.Username, nil
}

func (s *UserService) CheckUser(username string, password string, remoteIP string) *model.User {
	db := database.GetDB()

	user := &model.User{}
	err := db.Model(model.User{}).
		Where("username = ?", username).
		First(user).
		Error
	if database.IsNotFound(err) {
		return nil
	} else if err != nil {
		logger.Warning("check user err:", err, " IP: ", remoteIP)
		return nil
	}

	if !util.CheckPassword(password, user.Password) {
		return nil
	}

	if !util.IsHashedPassword(user.Password) {
		if hashedPass, err := util.HashPassword(password); err == nil {
			if err := db.Model(model.User{}).Where("id = ?", user.Id).Update("password", hashedPass).Error; err != nil {
				logger.Warning("unable to upgrade stored password", err)
			} else {
				user.Password = hashedPass
			}
		}
	}

	lastLoginTxt := time.Now().Format("2006-01-02 15:04:05") + " " + remoteIP
	err = db.Model(model.User{}).
		Where("username = ?", username).
		Update("last_logins", &lastLoginTxt).Error
	if err != nil {
		logger.Warning("unable to log login data", err)
	}
	return user
}

func (s *UserService) GetUsers() (*[]model.User, error) {
	var users []model.User
	db := database.GetDB()
	err := db.Model(model.User{}).Select("id,username,last_logins").Scan(&users).Error
	if err != nil {
		return nil, err
	}
	return &users, nil
}

func (s *UserService) ChangePass(id string, oldPass string, newUser string, newPass string) error {
	db := database.GetDB()
	user := &model.User{}
	err := db.Model(model.User{}).Where("id = ?", id).First(user).Error
	if err != nil || database.IsNotFound(err) {
		return err
	}
	if !util.CheckPassword(oldPass, user.Password) {
		return common.NewError("wrong password")
	}
	hashedPass, err := util.HashPassword(newPass)
	if err != nil {
		return err
	}
	user.Username = newUser
	user.Password = hashedPass
	return db.Save(user).Error
}

func (s *UserService) LoadTokens() ([]byte, error) {
	db := database.GetDB()
	var tokens []model.Tokens
	err := db.Model(model.Tokens{}).Preload("User").Where("expiry == 0 or expiry > ?", time.Now().Unix()).Find(&tokens).Error
	if err != nil {
		return nil, err
	}
	var result []map[string]interface{}
	for _, t := range tokens {
		result = append(result, map[string]interface{}{
			"token":    t.Token,
			"expiry":   t.Expiry,
			"username": t.User.Username,
		})
	}
	jsonResult, _ := json.MarshalIndent(result, "", "  ")
	return jsonResult, nil
}

func (s *UserService) GetUserTokens(username string) (*[]model.Tokens, error) {
	db := database.GetDB()
	var token []model.Tokens
	err := db.Model(model.Tokens{}).Select("id,desc,'****' as token,expiry,user_id").Where("user_id = (select id from users where username = ?)", username).Find(&token).Error
	if err != nil && !database.IsNotFound(err) {
		println(err.Error())
		return nil, err
	}
	return &token, nil
}

func (s *UserService) AddToken(username string, expiry int64, desc string) (string, error) {
	db := database.GetDB()
	var userId uint
	err := db.Model(model.User{}).Where("username = ?", username).Select("id").Scan(&userId).Error
	if err != nil {
		return "", err
	}
	if expiry > 0 {
		expiry = expiry*86400 + time.Now().Unix()
	}
	token := &model.Tokens{
		Token:  common.Random(32),
		Desc:   desc,
		Expiry: expiry,
		UserId: userId,
	}
	err = db.Create(token).Error
	if err != nil {
		return "", err
	}
	return token.Token, nil
}

func (s *UserService) DeleteToken(id string) error {
	db := database.GetDB()
	return db.Model(model.Tokens{}).Where("id = ?", id).Delete(&model.Tokens{}).Error
}
