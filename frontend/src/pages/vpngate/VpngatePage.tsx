import { useCallback, useEffect, useMemo, useState } from 'react';
import type { Key } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Col,
  ConfigProvider,
  Form,
  Input,
  InputNumber,
  Layout,
  Row,
  Select,
  Space,
  Spin,
  Statistic,
  Switch,
  Table,
  Tag,
  Typography,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import {
  CloudDownloadOutlined,
  CloudSyncOutlined,
  FieldTimeOutlined,
  PlayCircleOutlined,
  PoweroffOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';

import AppSidebar from '@/layouts/AppSidebar';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useTheme } from '@/hooks/useTheme';
import { HttpUtil } from '@/utils';
import { setMessageInstance } from '@/utils/messageBus';
import './VpngatePage.css';

type VpngateMode = 'auto' | 'fixed_country' | 'fixed_node';

interface VpngateEdition {
  name: string;
  countryLock: string;
}

interface VpngateConfig {
  enabled: boolean;
  mode: VpngateMode;
  country: string;
  countryLock: string;
  fixedNodeId: string;
  outboundTag: string;
  proxyHost: string;
  proxyPort: number;
  refreshInterval: number;
  probeInterval: number;
  failoverPolicy: string;
  maxProbeConcurrency: number;
  maxScanRows: number;
}

interface VpngateStatus {
  edition: VpngateEdition;
  config: VpngateConfig;
  state: string;
  running: boolean;
  proxyOk: boolean;
  proxyListening: boolean;
  exitIp: string;
  latencyMs: number;
  activeNodeId: string;
  lastError: string;
  lastMessage: string;
  lastFetchAt: number;
  lastProbeAt: number;
  lastSwitchAt: number;
  openvpnPid: number;
  dataDir: string;
  openvpnPath: string;
  tunSupported: boolean;
}

interface VpngateNode {
  nodeId: string;
  country: string;
  countryShort: string;
  hostName: string;
  ip: string;
  score: number;
  ping: number;
  speed: number;
  sessions: number;
  proto: string;
  remoteHost: string;
  remotePort: number;
  latencyMs: number;
  status: string;
  message: string;
  exitIp: string;
  fetchedAt: number;
  probedAt: number;
  active: boolean;
}

interface VpngateLog {
  level: string;
  module: string;
  message: string;
  createdAt: number;
}

const countries = ['JP', 'KR', 'US', 'TW', 'HK'];

function fmtTime(ts?: number) {
  if (!ts) return '-';
  return new Date(ts * 1000).toLocaleString();
}

function fmtSpeed(value?: number) {
  if (!value || value <= 0) return '-';
  const units = ['B/s', 'KB/s', 'MB/s', 'GB/s'];
  let n = value;
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i += 1;
  }
  return `${n.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function statusColor(status?: string) {
  switch (status) {
    case 'active':
    case 'available':
      return 'success';
    case 'testing':
      return 'processing';
    case 'unavailable':
      return 'error';
    default:
      return 'default';
  }
}

export default function VpngatePage() {
  const { t } = useTranslation();
  const { isMobile } = useMediaQuery();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const [messageApi, messageContextHolder] = message.useMessage();
  useEffect(() => { setMessageInstance(messageApi); }, [messageApi]);

  const [status, setStatus] = useState<VpngateStatus | null>(null);
  const [config, setConfig] = useState<VpngateConfig | null>(null);
  const [nodes, setNodes] = useState<VpngateNode[]>([]);
  const [logs, setLogs] = useState<VpngateLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState('');
  const [selectedRowKeys, setSelectedRowKeys] = useState<Key[]>([]);
  const [exitChecking, setExitChecking] = useState(false);

  const load = useCallback(async () => {
    const [statusMsg, nodesMsg, logsMsg] = await Promise.all([
      HttpUtil.get<VpngateStatus>('/panel/api/vpngate/status', undefined, { silent: true }),
      HttpUtil.get<VpngateNode[]>('/panel/api/vpngate/nodes', undefined, { silent: true }),
      HttpUtil.get<VpngateLog[]>('/panel/api/vpngate/logs', { limit: 120 }, { silent: true }),
    ]);
    if (statusMsg.success && statusMsg.obj) {
      setStatus(statusMsg.obj);
      setConfig(statusMsg.obj.config);
    }
    if (nodesMsg.success && nodesMsg.obj) setNodes(nodesMsg.obj);
    if (logsMsg.success && logsMsg.obj) setLogs(logsMsg.obj);
    setLoading(false);
  }, []);

  useEffect(() => {
    load();
    const id = window.setInterval(load, 15000);
    return () => window.clearInterval(id);
  }, [load]);

  const run = useCallback(async (label: string, fn: () => Promise<void>) => {
    setBusy(label);
    try {
      await fn();
      await load();
    } finally {
      setBusy('');
    }
  }, [load]);

  const saveConfig = useCallback(async () => {
    if (!config) return;
    await run('save', async () => {
      const msg = await HttpUtil.post<VpngateConfig>('/panel/api/vpngate/config', config);
      if (msg.success && msg.obj) setConfig(msg.obj);
    });
  }, [config, run]);

  const postAction = useCallback((action: string) => run(action, async () => {
    await HttpUtil.post(`/panel/api/vpngate/${action}`);
  }), [run]);

  const refreshNodes = useCallback(() => run('refresh', async () => {
    await HttpUtil.post('/panel/api/vpngate/refresh');
  }), [run]);

  const probeNodes = useCallback(() => run('probe', async () => {
    const ids = selectedRowKeys.map(String);
    await HttpUtil.post('/panel/api/vpngate/probe', { nodeIds: ids, limit: ids.length ? 0 : 30 });
  }), [run, selectedRowKeys]);

  const checkExitIp = useCallback(async () => {
    setExitChecking(true);
    try {
      const msg = await HttpUtil.post<{ ok: boolean; ip: string; latencyMs: number; error?: string }>('/panel/api/vpngate/exit-ip');
      if (msg.success && msg.obj?.ok) {
        messageApi.success(`${msg.obj.ip} (${msg.obj.latencyMs} ms)`);
      } else if (msg.obj?.error) {
        messageApi.error(msg.obj.error);
      }
      await load();
    } finally {
      setExitChecking(false);
    }
  }, [load, messageApi]);

  const countryLock = config?.countryLock || status?.edition?.countryLock || '';
  const fixedNodeOptions = useMemo(() => nodes.map((node) => ({
    value: node.nodeId,
    label: `${node.countryShort || '--'} ${node.ip} ${node.latencyMs ? `${node.latencyMs}ms` : ''}`,
  })), [nodes]);

  const columns = useMemo<ColumnsType<VpngateNode>>(() => [
    {
      title: 'Status',
      dataIndex: 'status',
      width: 120,
      render: (value: string, record) => (
        <Space size={4}>
          <Tag color={statusColor(value)}>{value || 'not_checked'}</Tag>
          {record.active && <Tag color="blue">active</Tag>}
        </Space>
      ),
    },
    {
      title: 'Country',
      dataIndex: 'countryShort',
      width: 100,
      render: (value: string, record) => <span>{value || '-'} {record.country ? `/${record.country}` : ''}</span>,
    },
    { title: 'IP', dataIndex: 'ip', width: 150 },
    {
      title: 'Remote',
      width: 180,
      render: (_, record) => `${record.proto || 'tcp'}://${record.remoteHost || record.ip}:${record.remotePort || '-'}`,
    },
    {
      title: 'Latency',
      dataIndex: 'latencyMs',
      width: 100,
      sorter: (a, b) => (a.latencyMs || 999999) - (b.latencyMs || 999999),
      render: (value?: number) => (value ? `${value} ms` : '-'),
    },
    {
      title: 'Speed',
      dataIndex: 'speed',
      width: 110,
      sorter: (a, b) => (a.speed || 0) - (b.speed || 0),
      render: fmtSpeed,
    },
    {
      title: 'Checked',
      dataIndex: 'probedAt',
      width: 180,
      render: fmtTime,
    },
    {
      title: 'Message',
      dataIndex: 'message',
      ellipsis: true,
    },
  ], []);

  const pageClass = useMemo(() => {
    const classes = ['vpngate-page'];
    if (isDark) classes.push('is-dark');
    if (isUltra) classes.push('is-ultra');
    return classes.join(' ');
  }, [isDark, isUltra]);

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <Layout className={pageClass}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <Spin spinning={loading} delay={200} description={t('loading')} size="large">
              <Row gutter={[isMobile ? 8 : 16, isMobile ? 8 : 16]}>
                <Col span={24}>
                  <Card size="small" className="summary-card">
                    <Row gutter={[16, 12]} align="middle">
                      <Col xs={12} md={6}>
                        <Statistic title="Gateway" value={status?.running ? 'Running' : 'Stopped'} prefix={<CloudSyncOutlined />} />
                      </Col>
                      <Col xs={12} md={6}>
                        <Statistic title="Proxy" value={status?.proxyListening ? 'Listening' : 'Closed'} />
                      </Col>
                      <Col xs={12} md={6}>
                        <Statistic title="Exit IP" value={status?.exitIp || '-'} />
                      </Col>
                      <Col xs={12} md={6}>
                        <Statistic title="Active Node" value={status?.activeNodeId || '-'} />
                      </Col>
                    </Row>
                  </Card>
                </Col>

                {countryLock && (
                  <Col span={24}>
                    <Alert type="info" showIcon message={`${status?.edition?.name || 'Smart VPNGate'} · Country lock: ${countryLock}`} />
                  </Col>
                )}
                {status?.lastError && (
                  <Col span={24}>
                    <Alert type="error" showIcon message={status.lastError} />
                  </Col>
                )}

                <Col xs={24} xl={9}>
                  <Card size="small" title="Settings" className="vpngate-panel-card">
                    <Form layout="vertical" size="middle">
                      <Row gutter={12}>
                        <Col span={12}>
                          <Form.Item label="Enabled">
                            <Switch
                              checked={!!config?.enabled}
                              onChange={(enabled) => setConfig((prev) => prev ? { ...prev, enabled } : prev)}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Mode">
                            <Select
                              value={config?.mode}
                              onChange={(mode) => setConfig((prev) => prev ? { ...prev, mode } : prev)}
                              options={[
                                { value: 'auto', label: 'Smart auto' },
                                { value: 'fixed_country', label: 'Fixed country' },
                                { value: 'fixed_node', label: 'Fixed node' },
                              ]}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Country">
                            <Select
                              value={countryLock || config?.country || undefined}
                              disabled={!!countryLock}
                              onChange={(country) => setConfig((prev) => prev ? { ...prev, country } : prev)}
                              options={(countryLock ? [countryLock] : countries).map((value) => ({ value, label: value }))}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Fixed node">
                            <Select
                              allowClear
                              showSearch
                              value={config?.fixedNodeId || undefined}
                              disabled={config?.mode !== 'fixed_node'}
                              onChange={(fixedNodeId) => setConfig((prev) => prev ? { ...prev, fixedNodeId: fixedNodeId || '' } : prev)}
                              options={fixedNodeOptions}
                              optionFilterProp="label"
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Refresh interval">
                            <InputNumber
                              min={5}
                              max={1440}
                              addonAfter="min"
                              value={config?.refreshInterval}
                              onChange={(refreshInterval) => setConfig((prev) => prev ? { ...prev, refreshInterval: Number(refreshInterval || 360) } : prev)}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Probe interval">
                            <InputNumber
                              min={5}
                              max={1440}
                              addonAfter="min"
                              value={config?.probeInterval}
                              onChange={(probeInterval) => setConfig((prev) => prev ? { ...prev, probeInterval: Number(probeInterval || 60) } : prev)}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Proxy host">
                            <Input
                              value={config?.proxyHost}
                              onChange={(e) => setConfig((prev) => prev ? { ...prev, proxyHost: e.target.value } : prev)}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Proxy port">
                            <InputNumber
                              min={1}
                              max={65535}
                              value={config?.proxyPort}
                              onChange={(proxyPort) => setConfig((prev) => prev ? { ...prev, proxyPort: Number(proxyPort || 7928) } : prev)}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Failover">
                            <Select
                              value={config?.failoverPolicy}
                              onChange={(failoverPolicy) => setConfig((prev) => prev ? { ...prev, failoverPolicy } : prev)}
                              options={[
                                { value: 'auto_switch', label: 'Auto switch' },
                                { value: 'retry_fixed', label: 'Retry fixed' },
                                { value: 'stop', label: 'Stop' },
                              ]}
                            />
                          </Form.Item>
                        </Col>
                        <Col span={12}>
                          <Form.Item label="Outbound tag">
                            <Input
                              value={config?.outboundTag}
                              onChange={(e) => setConfig((prev) => prev ? { ...prev, outboundTag: e.target.value } : prev)}
                            />
                          </Form.Item>
                        </Col>
                      </Row>
                      <Space wrap>
                        <Button type="primary" icon={<CloudDownloadOutlined />} loading={busy === 'save'} onClick={saveConfig}>Save</Button>
                        <Button icon={<PlayCircleOutlined />} loading={busy === 'start'} onClick={() => postAction('start')}>Start</Button>
                        <Button icon={<PoweroffOutlined />} loading={busy === 'stop'} onClick={() => postAction('stop')}>Stop</Button>
                        <Button icon={<ReloadOutlined />} loading={busy === 'restart'} onClick={() => postAction('restart')}>Restart</Button>
                      </Space>
                    </Form>
                  </Card>
                </Col>

                <Col xs={24} xl={15}>
                  <Card
                    size="small"
                    title="Nodes"
                    className="vpngate-panel-card"
                    extra={(
                      <Space wrap>
                        <Button icon={<CloudDownloadOutlined />} loading={busy === 'refresh'} onClick={refreshNodes}>Refresh</Button>
                        <Button icon={<ThunderboltOutlined />} loading={busy === 'probe'} onClick={probeNodes}>Probe</Button>
                        <Button icon={<FieldTimeOutlined />} loading={exitChecking} onClick={checkExitIp}>Exit IP</Button>
                      </Space>
                    )}
                  >
                    <Table<VpngateNode>
                      rowKey="nodeId"
                      size="small"
                      columns={columns}
                      dataSource={nodes}
                      scroll={{ x: 980 }}
                      pagination={{ pageSize: 12, showSizeChanger: true }}
                      rowSelection={{
                        selectedRowKeys,
                        onChange: setSelectedRowKeys,
                      }}
                    />
                  </Card>
                </Col>

                <Col span={24}>
                  <Card size="small" title="Logs" className="vpngate-panel-card">
                    <div className="vpngate-logs">
                      {logs.length === 0 ? (
                        <Typography.Text type="secondary">No logs</Typography.Text>
                      ) : logs.map((entry, index) => (
                        <div className="vpngate-log-line" key={`${entry.createdAt}-${index}`}>
                          <span>{fmtTime(entry.createdAt)}</span>
                          <Tag color={entry.level === 'ERROR' ? 'error' : entry.level === 'WARNING' ? 'warning' : 'default'}>{entry.level}</Tag>
                          <strong>{entry.module}</strong>
                          <span>{entry.message}</span>
                        </div>
                      ))}
                    </div>
                  </Card>
                </Col>
              </Row>
            </Spin>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
