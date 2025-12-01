import json
import os
from typing import Dict, Any, List, Optional

class ConfigManager:
    """配置文件管理器"""

    def __init__(self, config_file: str = "frp_config.json"):
        self.config_file = config_file
        self.config = self.load_config()

    def load_config(self) -> Dict[str, Any]:
        """
        加载配置文件

        Returns:
            Dict[str, Any]: 配置数据
        """
        try:
            if os.path.exists(self.config_file):
                with open(self.config_file, 'r', encoding='utf-8') as f:
                    return json.load(f)
            else:
                # 返回默认配置
                return self.get_default_config()
        except Exception:
            return self.get_default_config()

    def save_config(self) -> bool:
        """
        保存配置文件

        Returns:
            bool: 保存是否成功
        """
        try:
            with open(self.config_file, 'w', encoding='utf-8') as f:
                json.dump(self.config, f, indent=4, ensure_ascii=False)
            return True
        except Exception:
            return False

    def get_default_config(self) -> Dict[str, Any]:
        """
        获取默认配置

        Returns:
            Dict[str, Any]: 默认配置数据
        """
        return {
            "ssh_config": {
                "host": "",
                "port": 22,
                "username": "",
                "password": "",
                "use_key": False,
                "key_path": ""
            },
            "frp_config": {
                "version": "v0.52.3",
                "install_path": "/opt/frp",
                "os_type": "linux",
                "arch": "amd64",
                "server_port": 7000,
                "dashboard_port": 7500,
                "dashboard_user": "admin",
                "dashboard_password": "",
                "enable_dashboard": True
            },
            "tunnel_configs": [
                # {
                #     "name": "ssh",
                #     "type": "tcp",
                #     "local_ip": "127.0.0.1",
                #     "local_port": 22,
                #     "remote_port": 2222,
                #     "custom_domains": []
                # }
            ],
            "app_settings": {
                "auto_save": True,
                "log_level": "INFO",
                "window_geometry": "",
                "recent_servers": []
            }
        }

    def get_ssh_config(self) -> Dict[str, Any]:
        """获取SSH配置"""
        return self.config.get("ssh_config", {})

    def set_ssh_config(self, ssh_config: Dict[str, Any]):
        """设置SSH配置"""
        self.config["ssh_config"] = ssh_config
        if self.config.get("app_settings", {}).get("auto_save", True):
            self.save_config()

    def get_frp_config(self) -> Dict[str, Any]:
        """获取FRP配置"""
        return self.config.get("frp_config", {})

    def set_frp_config(self, frp_config: Dict[str, Any]):
        """设置FRP配置"""
        self.config["frp_config"] = frp_config
        if self.config.get("app_settings", {}).get("auto_save", True):
            self.save_config()

    def get_tunnel_configs(self) -> List[Dict[str, Any]]:
        """获取穿透配置列表"""
        return self.config.get("tunnel_configs", [])

    def set_tunnel_configs(self, tunnel_configs: List[Dict[str, Any]]):
        """设置穿透配置列表"""
        self.config["tunnel_configs"] = tunnel_configs
        if self.config.get("app_settings", {}).get("auto_save", True):
            self.save_config()

    def add_tunnel_config(self, tunnel_config: Dict[str, Any]) -> bool:
        """
        添加穿透配置

        Args:
            tunnel_config: 穿透配置

        Returns:
            bool: 添加是否成功
        """
        try:
            tunnels = self.get_tunnel_configs()
            tunnels.append(tunnel_config)
            self.set_tunnel_configs(tunnels)
            return True
        except Exception:
            return False

    def remove_tunnel_config(self, index: int) -> bool:
        """
        删除穿透配置

        Args:
            index: 配置索引

        Returns:
            bool: 删除是否成功
        """
        try:
            tunnels = self.get_tunnel_configs()
            if 0 <= index < len(tunnels):
                tunnels.pop(index)
                self.set_tunnel_configs(tunnels)
                return True
            return False
        except Exception:
            return False

    def update_tunnel_config(self, index: int, tunnel_config: Dict[str, Any]) -> bool:
        """
        更新穿透配置

        Args:
            index: 配置索引
            tunnel_config: 新的穿透配置

        Returns:
            bool: 更新是否成功
        """
        try:
            tunnels = self.get_tunnel_configs()
            if 0 <= index < len(tunnels):
                tunnels[index] = tunnel_config
                self.set_tunnel_configs(tunnels)
                return True
            return False
        except Exception:
            return False

    def get_tunnel_config(self, index: int) -> Optional[Dict[str, Any]]:
        """
        获取指定索引的穿透配置

        Args:
            index: 配置索引

        Returns:
            Optional[Dict[str, Any]]: 穿透配置
        """
        tunnels = self.get_tunnel_configs()
        if 0 <= index < len(tunnels):
            return tunnels[index]
        return None

    def get_app_settings(self) -> Dict[str, Any]:
        """获取应用设置"""
        return self.config.get("app_settings", {})

    def set_app_settings(self, app_settings: Dict[str, Any]):
        """设置应用设置"""
        self.config["app_settings"] = app_settings
        if app_settings.get("auto_save", True):
            self.save_config()

    def add_recent_server(self, server_info: Dict[str, Any], max_recent: int = 5) -> bool:
        """
        添加最近使用的服务器

        Args:
            server_info: 服务器信息
            max_recent: 最大保存数量

        Returns:
            bool: 添加是否成功
        """
        try:
            app_settings = self.get_app_settings()
            recent_servers = app_settings.get("recent_servers", [])

            # 移除已存在的相同服务器
            recent_servers = [s for s in recent_servers
                            if s.get("host") != server_info.get("host")
                            or s.get("port") != server_info.get("port")]

            # 添加到开头
            recent_servers.insert(0, {
                "host": server_info.get("host", ""),
                "port": server_info.get("port", 22),
                "username": server_info.get("username", ""),
                "last_used": server_info.get("last_used", "")
            })

            # 限制数量
            recent_servers = recent_servers[:max_recent]

            app_settings["recent_servers"] = recent_servers
            self.set_app_settings(app_settings)
            return True

        except Exception:
            return False

    def get_recent_servers(self) -> List[Dict[str, Any]]:
        """获取最近使用的服务器列表"""
        return self.get_app_settings().get("recent_servers", [])

    def export_config(self, export_path: str, include_sensitive: bool = False) -> bool:
        """
        导出配置

        Args:
            export_path: 导出路径
            include_sensitive: 是否包含敏感信息

        Returns:
            bool: 导出是否成功
        """
        try:
            export_config = self.config.copy()

            # 如果不包含敏感信息，则清除密码等
            if not include_sensitive:
                export_config["ssh_config"]["password"] = ""
                export_config["frp_config"]["dashboard_password"] = ""

            with open(export_path, 'w', encoding='utf-8') as f:
                json.dump(export_config, f, indent=4, ensure_ascii=False)

            return True

        except Exception:
            return False

    def import_config(self, import_path: str, merge_mode: bool = True) -> bool:
        """
        导入配置

        Args:
            import_path: 导入路径
            merge_mode: 合并模式，如果为True则合并配置，否则完全替换

        Returns:
            bool: 导入是否成功
        """
        try:
            with open(import_path, 'r', encoding='utf-8') as f:
                imported_config = json.load(f)

            if merge_mode:
                # 合并配置
                for key, value in imported_config.items():
                    if key in self.config:
                        if isinstance(value, dict) and isinstance(self.config[key], dict):
                            self.config[key].update(value)
                        else:
                            self.config[key] = value
                    else:
                        self.config[key] = value
            else:
                # 完全替换
                self.config = imported_config

            return self.save_config()

        except Exception:
            return False

    def reset_config(self) -> bool:
        """
        重置配置为默认值

        Returns:
            bool: 重置是否成功
        """
        try:
            self.config = self.get_default_config()
            return self.save_config()
        except Exception:
            return False

    def validate_tunnel_config(self, tunnel_config: Dict[str, Any]) -> List[str]:
        """
        验证穿透配置

        Args:
            tunnel_config: 穿透配置

        Returns:
            List[str]: 错误信息列表，为空表示验证通过
        """
        errors = []

        required_fields = ["name", "type", "local_port"]
        for field in required_fields:
            if field not in tunnel_config or not tunnel_config[field]:
                errors.append(f"缺少必填字段: {field}")

        # 验证端口
        try:
            local_port = int(tunnel_config.get("local_port", 0))
            if local_port < 1 or local_port > 65535:
                errors.append("本地端口范围应在1-65535之间")
        except (ValueError, TypeError):
            errors.append("本地端口必须为数字")

        # 验证类型
        valid_types = ["tcp", "udp", "http", "https", "tcpmux", "stcp", "xtcp"]
        tunnel_type = tunnel_config.get("type", "")
        if tunnel_type not in valid_types:
            errors.append(f"无效的穿透类型: {tunnel_type}")

        # TCP/UDP类型需要远程端口
        if tunnel_type in ["tcp", "udp"]:
            if "remote_port" not in tunnel_config:
                errors.append("TCP/UDP类型需要指定远程端口")
            else:
                try:
                    remote_port = int(tunnel_config.get("remote_port", 0))
                    if remote_port < 1 or remote_port > 65535:
                        errors.append("远程端口范围应在1-65535之间")
                except (ValueError, TypeError):
                    errors.append("远程端口必须为数字")

        # HTTP/HTTPS类型需要域名
        if tunnel_type in ["http", "https"]:
            if not tunnel_config.get("custom_domains"):
                errors.append("HTTP/HTTPS类型需要指定域名")

        return errors

    def get_server_config_text(self, ssh_config: Dict[str, Any], frp_config: Dict[str, Any]) -> str:
        """
        生成服务端配置文本

        Args:
            ssh_config: SSH配置
            frp_config: FRP配置

        Returns:
            str: 配置文本
        """
        from frp_installer import FrpInstaller
        installer = FrpInstaller()
        return installer.generate_server_config(
            bind_port=frp_config.get("server_port", 7000),
            dashboard_port=frp_config.get("dashboard_port", 7500),
            dashboard_user=frp_config.get("dashboard_user", "admin"),
            dashboard_password=frp_config.get("dashboard_password", ""),
            enable_dashboard=frp_config.get("enable_dashboard", True)
        )

    def get_client_config_text(self, ssh_config: Dict[str, Any], frp_config: Dict[str, Any]) -> str:
        """
        生成客户端配置文本

        Args:
            ssh_config: SSH配置
            frp_config: FRP配置

        Returns:
            str: 配置文本
        """
        from frp_installer import FrpInstaller
        installer = FrpInstaller()
        return installer.generate_client_config(
            server_addr=ssh_config.get("host", ""),
            server_port=frp_config.get("server_port", 7000),
            tunnels=self.get_tunnel_configs()
        )