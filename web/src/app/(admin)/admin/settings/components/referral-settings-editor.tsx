"use client";

import { Alert, Card, Col, Flex, Form, InputNumber, Row, Space, Switch, Typography } from "antd";
import { HandCoins } from "lucide-react";

export function ReferralSettingsEditor() {
    const enabled = Form.useWatch(["private", "referral", "enabled"]) === true;

    return (
        <Flex vertical gap={16}>
            <Alert type="info" showIcon message="邀请规则只对注册时绑定了邀请码的用户生效：新用户注册成功后立即向邀请人发放注册奖励算力（填 0 关闭）；首充返佣开启时，被邀请人首笔充值成功按实付金额向邀请人入账人民币余额，后续充值不再返佣。" />
            <Card
                size="small"
                title={
                    <Space>
                        <HandCoins className="size-4" />
                        邀请奖励与返佣规则
                    </Space>
                }
                extra={
                    <Form.Item name={["private", "referral", "enabled"]} noStyle valuePropName="checked">
                        <Switch checkedChildren="首充返佣已开" unCheckedChildren="首充返佣已关" />
                    </Form.Item>
                }
            >
                <Row gutter={16}>
                    <Col xs={24} md={10}>
                        <Form.Item name={["private", "referral", "registerRewardCredits"]} label="邀请注册奖励算力" extra="好友使用邀请码注册成功时，立即发放到邀请人的个人算力；填写 0 关闭。">
                            <InputNumber className="!w-full" min={0} max={100000} precision={0} addonAfter="点" />
                        </Form.Item>
                    </Col>
                    <Col xs={24} md={10}>
                        <Form.Item name={["private", "referral", "commissionRate"]} label="首充返佣比例" extra="按首笔充值的实际支付金额计算，取整到分；填写 0% 会自动关闭首充返佣。">
                            <InputNumber className="!w-full" min={0} max={100} precision={0} disabled={!enabled} addonAfter="%" />
                        </Form.Item>
                    </Col>
                </Row>
                <Typography.Paragraph type="secondary" className="!mb-0">
                    例如邀请注册奖励 20 点、首充返佣比例 10%：好友注册成功后邀请人立得 20 点算力，好友首充实付 ¥98 时邀请人再得 ¥9.80 余额（与算力点独立记账）。
                </Typography.Paragraph>
            </Card>
        </Flex>
    );
}
