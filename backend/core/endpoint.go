package core

import (
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util/common"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
)

func (c *Core) AddInbound(config []byte) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	var err error
	var inbound_config option.Inbound
	err = inbound_config.UnmarshalJSONContext(instance.runtimeCtx, config)
	if err != nil {
		return err
	}

	err = instance.inbound.Create(
		instance.runtimeCtx,
		instance.router,
		instance.logFactory.NewLogger("inbound/"+inbound_config.Type+"["+inbound_config.Tag+"]"),
		inbound_config.Tag,
		inbound_config.Type,
		inbound_config.Options)
	if err != nil {
		return err
	}

	return nil
}

func (c *Core) RemoveInbound(tag string) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	logger.Info("remove inbound: ", tag)
	return instance.inbound.Remove(tag)
}

func (c *Core) AddOutbound(config []byte) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	var err error
	var outbound_config option.Outbound

	err = outbound_config.UnmarshalJSONContext(instance.runtimeCtx, config)
	if err != nil {
		return err
	}

	outboundCtx := adapter.WithContext(instance.runtimeCtx, &adapter.InboundContext{
		Outbound: outbound_config.Tag,
	})

	err = instance.outbound.Create(
		outboundCtx,
		instance.router,
		instance.logFactory.NewLogger("outbound/"+outbound_config.Type+"["+outbound_config.Tag+"]"),
		outbound_config.Tag,
		outbound_config.Type,
		outbound_config.Options)
	if err != nil {
		return err
	}

	return nil
}

func (c *Core) RemoveOutbound(tag string) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	logger.Info("remove outbound: ", tag)
	return instance.outbound.Remove(tag)
}

func (c *Core) AddEndpoint(config []byte) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	var err error
	var endpoint_config option.Endpoint

	err = endpoint_config.UnmarshalJSONContext(instance.runtimeCtx, config)
	if err != nil {
		return err
	}

	err = instance.endpoint.Create(
		instance.runtimeCtx,
		instance.router,
		instance.logFactory.NewLogger("endpoint/"+endpoint_config.Type+"["+endpoint_config.Tag+"]"),
		endpoint_config.Tag,
		endpoint_config.Type,
		endpoint_config.Options)
	if err != nil {
		return err
	}

	return nil
}

func (c *Core) RemoveEndpoint(tag string) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	logger.Info("remove endpoint: ", tag)
	return instance.endpoint.Remove(tag)
}

func (c *Core) AddService(config []byte) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	var err error
	var srv_config option.Service

	err = srv_config.UnmarshalJSONContext(instance.runtimeCtx, config)
	if err != nil {
		return err
	}

	err = instance.service.Create(
		instance.runtimeCtx,
		instance.logFactory.NewLogger("service/"+srv_config.Type+"["+srv_config.Tag+"]"),
		srv_config.Tag,
		srv_config.Type,
		srv_config.Options)
	if err != nil {
		return err
	}

	return nil
}

func (c *Core) RemoveService(tag string) error {
	instance := c.GetInstance()
	if instance == nil {
		return common.NewError("sing-box is not running")
	}
	logger.Info("remove service: ", tag)
	return instance.service.Remove(tag)
}
