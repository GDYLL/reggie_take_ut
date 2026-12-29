package model

import "reggie_take_ut/pkg/types"

// AddressBook 地址簿实体
type AddressBook struct {
	ID           types.ID  `json:"id"`
	UserID       types.ID  `json:"userId"`       // 用户id
	Consignee    string    `json:"consignee"`    // 收货人
	Phone        string    `json:"phone"`        // 手机号
	Sex          string    `json:"sex"`          // 性别 0 女 1 男
	ProvinceCode string    `json:"provinceCode"` // 省级区划编号
	ProvinceName string    `json:"provinceName"` // 省级名称
	CityCode     string    `json:"cityCode"`     // 市级区划编号
	CityName     string    `json:"cityName"`     // 市级名称
	DistrictCode string    `json:"districtCode"` // 区级区划编号
	DistrictName string    `json:"districtName"` // 区级名称
	Detail       string    `json:"detail"`       // 详细地址
	Label        string    `json:"label"`        // 标签
	IsDefault    types.Int `json:"isDefault"`    // 是否默认 0 否 1是
	Audit
}
