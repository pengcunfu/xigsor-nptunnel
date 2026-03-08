"""
FRP穿透规则管理器

管理FRP穿透规则的配置、验证和生成
"""

from typing import Dict, List, Tuple, Optional
from tunnel_templates import TunnelTemplates


class TunnelManager:
    """穿透规则管理器"""

    def __init__(self, config_manager):
        """
        初始化穿透规则管理器

        Args:
            config_manager: 配置管理器实例
        """
        self.config_manager = config_manager
        self.templates = TunnelTemplates()

    def add_tunnel_from_template(self,
                                 template_id: str,
                                 custom_config: Dict = None) -> Tuple[bool, str]:
        """
        从模板添加穿透规则

        Args:
            template_id: 模板ID
            custom_config: 自定义配置（会覆盖模板配置）

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            # 获取模板
            template = self.templates.get_template(template_id)
            if not template:
                return False, f"模板 '{template_id}' 不存在"

            # 应用自定义配置
            if custom_config:
                template.update(custom_config)

            # 验证配置
            valid, errors = self.templates.validate_template(template)
            if not valid:
                return False, f"配置验证失败: {'; '.join(errors)}"

            # 添加到配置管理器
            if self.config_manager.add_tunnel_config(template):
                return True, f"穿透规则 '{template['name']}' 添加成功"
            else:
                return False, "添加穿透规则失败"

        except Exception as e:
            return False, f"添加穿透规则异常: {str(e)}"

    def validate_tunnel_config(self, config: Dict) -> Tuple[bool, List[str]]:
        """
        验证穿透规则配置

        Args:
            config: 穿透规则配置

        Returns:
            tuple[bool, List[str]]: (是否有效, 错误列表)
        """
        return self.templates.validate_template(config)

    def export_tunnels_as_toml(self,
                              tunnels: List[Dict],
                              server_addr: str = "127.0.0.1",
                              server_port: int = 7000,
                              is_server: bool = False) -> str:
        """
        导出穿透规则为TOML格式配置

        Args:
            tunnels: 穿透规则列表
            server_addr: 服务器地址
            server_port: 服务器端口
            is_server: 是否为服务端配置

        Returns:
            str: TOML格式配置
        """
        if is_server:
            return self._generate_server_toml(tunnels)
        else:
            return self._generate_client_toml(tunnels, server_addr, server_port)

    def _generate_server_toml(self, tunnels: List[Dict]) -> str:
        """生成服务端TOML配置"""
        lines = ["[common]", f"bind_port = 7000", ""]

        # 从第一个tunnel获取dashboard配置
        if tunnels:
            # 假设配置中有dashboard相关设置
            dashboard_enabled = True
            dashboard_port = 7500
            dashboard_user = "admin"
            dashboard_password = ""

            lines.extend([
                "[dashboard]",
                "dashboard_addr = 0.0.0.0",
                f"dashboard_port = {dashboard_port}",
                f"dashboard_user = {dashboard_user}",
                f"dashboard_pwd = {dashboard_password}",
                ""
            ])

        return "\n".join(lines)

    def _generate_client_toml(self,
                              tunnels: List[Dict],
                              server_addr: str,
                              server_port: int) -> str:
        """生成客户端TOML配置"""
        lines = [
            "[common]",
            f"server_addr = {server_addr}",
            f"server_port = {server_port}",
            ""
        ]

        for i, tunnel in enumerate(tunnels):
            tunnel_type = tunnel.get('type', 'tcp')
            name = tunnel.get('name', f'tunnel_{i}')

            lines.append(f"[[proxies]]")
            lines.append(f'name = "{name}"')
            lines.append(f'type = "{tunnel_type}"')
            lines.append(f'localIP = "{tunnel.get("local_ip", "127.0.0.1")}"')
            lines.append(f'localPort = {tunnel.get("local_port", 22)}')

            if tunnel_type in ['tcp', 'udp']:
                lines.append(f'remotePort = {tunnel.get("remote_port", 2222 + i)}')
            elif tunnel_type in ['http', 'https']:
                domains = tunnel.get('custom_domains', [])
                if domains:
                    lines.append(f'customDomains = ["{", ".join(domains)}"]')

            lines.append("")

        return "\n".join(lines)

    def export_tunnels_as_ini(self,
                              tunnels: List[Dict],
                              server_addr: str = "127.0.0.1",
                              server_port: int = 7000,
                              is_server: bool = False) -> str:
        """
        导出穿透规则为INI格式配置（兼容旧版本）

        Args:
            tunnels: 穿透规则列表
            server_addr: 服务器地址
            server_port: 服务器端口
            is_server: 是否为服务端配置

        Returns:
            str: INI格式配置
        """
        if is_server:
            return self._generate_server_ini(tunnels)
        else:
            return self._generate_client_ini(tunnels, server_addr, server_port)

    def _generate_server_ini(self, tunnels: List[Dict]) -> str:
        """生成服务端INI配置"""
        lines = [
            "[common]",
            "bind_port = 7000",
            ""
        ]

        # Dashboard配置
        lines.extend([
            "[dashboard]",
            "dashboard_addr = 0.0.0.0",
            "dashboard_port = 7500",
            "dashboard_user = admin",
            "dashboard_pwd = ",
            ""
        ])

        return "\n".join(lines)

    def _generate_client_ini(self,
                             tunnels: List[Dict],
                             server_addr: str,
                             server_port: int) -> str:
        """生成客户端INI配置"""
        lines = [
            "[common]",
            f"server_addr = {server_addr}",
            f"server_port = {server_port}",
            ""
        ]

        for i, tunnel in enumerate(tunnels):
            tunnel_type = tunnel.get('type', 'tcp')
            name = tunnel.get('name', f'tunnel_{i}')

            lines.append(f"[{name}]")
            lines.append(f"type = {tunnel_type}")
            lines.append(f"local_ip = {tunnel.get('local_ip', '127.0.0.1')}")
            lines.append(f"local_port = {tunnel.get('local_port', 22)}")

            if tunnel_type in ['tcp', 'udp']:
                lines.append(f"remote_port = {tunnel.get('remote_port', 2222 + i)}")
            elif tunnel_type in ['http', 'https']:
                domains = tunnel.get('custom_domains', [])
                if domains:
                    lines.append(f"custom_domains = {','.join(domains)}")

            lines.append("")

        return "\n".join(lines)

    def get_recommended_remote_port(self,
                                    local_port: int,
                                    existing_tunnels: List[Dict]) -> int:
        """
        获取推荐的远程端口

        Args:
            local_port: 本地端口
            existing_tunnels: 已存在的穿透规则

        Returns:
            int: 推荐的远程端口
        """
        # 常用端口的映射规则
        port_mappings = {
            22: 2222,      # SSH
            80: 8080,      # HTTP
            443: 8443,     # HTTPS
            3389: 33389,   # RDP
            5900: 5900,    # VNC
            445: 8445,     # SMB
            21: 2121,      # FTP
            3306: 3306,    # MySQL
            6379: 6379,    # Redis
            27017: 27017,  # MongoDB
            5432: 5432,    # PostgreSQL
            53: 5353,      # DNS
        }

        # 获取已使用的端口
        used_ports = set()
        for tunnel in existing_tunnels:
            remote_port = tunnel.get('remote_port')
            if remote_port:
                used_ports.add(remote_port)

        # 尝试使用预设映射
        recommended = port_mappings.get(local_port, local_port + 10000)

        # 如果端口已被使用，递增查找可用端口
        while recommended in used_ports:
            recommended += 1

        return recommended

    def import_tunnels_from_ini(self, ini_content: str) -> List[Dict]:
        """
        从INI配置导入穿透规则

        Args:
            ini_content: INI格式配置内容

        Returns:
            List[Dict]: 穿透规则列表
        """
        tunnels = []
        lines = ini_content.split('\n')

        current_tunnel = None
        for line in lines:
            line = line.strip()

            # 跳过空行和注释
            if not line or line.startswith('#'):
                continue

            # 新的section
            if line.startswith('[') and line.endswith(']'):
                if current_tunnel:
                    tunnels.append(current_tunnel)

                name = line[1:-1]
                if name == 'common':
                    current_tunnel = None
                    continue

                current_tunnel = {
                    'name': name,
                    'type': 'tcp',
                    'local_ip': '127.0.0.1',
                    'local_port': 22,
                    'remote_port': 2222,
                    'custom_domains': []
                }

            # 解析配置项
            elif '=' in line and current_tunnel:
                key, value = line.split('=', 1)
                key = key.strip()
                value = value.strip()

                if key == 'type':
                    current_tunnel['type'] = value
                elif key == 'local_ip':
                    current_tunnel['local_ip'] = value
                elif key == 'local_port':
                    try:
                        current_tunnel['local_port'] = int(value)
                    except ValueError:
                        pass
                elif key == 'remote_port':
                    try:
                        current_tunnel['remote_port'] = int(value)
                    except ValueError:
                        pass
                elif key == 'custom_domains':
                    if value:
                        current_tunnel['custom_domains'] = [d.strip() for d in value.split(',')]

        # 添加最后一个tunnel
        if current_tunnel:
            tunnels.append(current_tunnel)

        return tunnels

    def get_tunnel_summary(self, tunnels: List[Dict]) -> Dict:
        """
        获取穿透规则摘要

        Args:
            tunnels: 穿透规则列表

        Returns:
            Dict: 摘要信息
        """
        summary = {
            'total': len(tunnels),
            'by_type': {},
            'by_category': {}
        }

        for tunnel in tunnels:
            tunnel_type = tunnel.get('type', 'unknown')
            summary['by_type'][tunnel_type] = summary['by_type'].get(tunnel_type, 0) + 1

            # 根据模板查找分类
            template_id = tunnel.get('id', '')
            if template_id:
                template = self.templates.get_template(template_id)
                if template:
                    category = template.get('category', '未分类')
                    summary['by_category'][category] = summary['by_category'].get(category, 0) + 1

        return summary
