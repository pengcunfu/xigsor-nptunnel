import os
import tempfile
import requests
# import tar.gz
from typing import Dict, Any, Optional, Callable
from ssh_manager import SSHManager

class FrpInstaller:
    """FRP安装器类"""

    def __init__(self):
        self.ssh_manager = SSHManager()
        self.download_base_url = "https://github.com/fatedier/frp/releases/download"

    def install_frp_on_server(self,
                            host: str,
                            port: int,
                            username: str,
                            password: Optional[str] = None,
                            key_path: Optional[str] = None,
                            version: str = "v0.52.3",
                            install_path: str = "/opt/frp",
                            os_type: str = "linux",
                            arch: str = "amd64",
                            progress_callback: Optional[Callable] = None) -> bool:
        """
        在远程服务器上安装FRP

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            version: FRP版本
            install_path: 安装路径
            os_type: 操作系统类型
            arch: 系统架构
            progress_callback: 进度回调函数

        Returns:
            bool: 安装是否成功
        """
        try:
            # 1. 连接到服务器
            if progress_callback:
                progress_callback("正在连接服务器...")

            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH密钥连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH密码连接失败")

            # 2. 获取系统信息
            if progress_callback:
                progress_callback("正在获取系统信息...")

            system_info = self._get_compatible_system_info(os_type, arch)

            # 3. 下载FRP包
            if progress_callback:
                progress_callback("正在下载FRP包...")

            frp_package_path = self._download_frp_package(version, system_info, progress_callback)

            # 4. 上传到服务器
            if progress_callback:
                progress_callback("正在上传FRP包到服务器...")

            self._upload_frp_to_server(frp_package_path, install_path, progress_callback)

            # 5. 解压和安装
            if progress_callback:
                progress_callback("正在解压和安装FRP...")

            self._extract_and_install_frp(frp_package_path, install_path, progress_callback)

            # 6. 创建systemd服务
            if progress_callback:
                progress_callback("正在创建系统服务...")

            self._create_systemd_service(install_path, progress_callback)

            # 7. 设置权限
            if progress_callback:
                progress_callback("正在设置文件权限...")

            self._set_permissions(install_path)

            if progress_callback:
                progress_callback("FRP安装完成!")

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"安装失败: {str(e)}")
            return False
        finally:
            self.ssh_manager.disconnect()

    def _get_compatible_system_info(self, os_type: str, arch: str) -> Dict[str, str]:
        """
        获取兼容的系统信息

        Args:
            os_type: 操作系统类型
            arch: 系统架构

        Returns:
            Dict[str, str]: 系统信息字典
        """
        # 转换架构名称
        arch_mapping = {
            "amd64": "amd64",
            "arm64": "arm64",
            "386": "386",
            "arm": "armv6",
        }

        system_arch = arch_mapping.get(arch, "amd64")

        return {
            "os_type": os_type,
            "arch": system_arch,
            "package_name": f"frp_{version}_{os_type}_{system_arch}"
        }

    def _download_frp_package(self, version: str, system_info: Dict[str, str], progress_callback: Optional[Callable] = None) -> str:
        """
        下载FRP包

        Args:
            version: 版本号
            system_info: 系统信息
            progress_callback: 进度回调

        Returns:
            str: 下载的文件路径
        """
        try:
            package_name = f"frp_{version}_{system_info['os_type']}_{system_info['arch']}"
            download_url = f"{self.download_base_url}/{version}/{package_name}.tar.gz"

            # 创建临时目录
            temp_dir = tempfile.mkdtemp()
            package_path = os.path.join(temp_dir, f"{package_name}.tar.gz")

            if progress_callback:
                progress_callback(f"正在从 {download_url} 下载...")

            # 下载文件
            response = requests.get(download_url, stream=True)
            response.raise_for_status()

            total_size = int(response.headers.get('content-length', 0))
            downloaded_size = 0

            with open(package_path, 'wb') as f:
                for chunk in response.iter_content(chunk_size=8192):
                    if chunk:
                        f.write(chunk)
                        downloaded_size += len(chunk)

                        if progress_callback and total_size > 0:
                            progress_percent = (downloaded_size / total_size) * 100
                            progress_callback(f"下载进度: {progress_percent:.1f}%")

            if progress_callback:
                progress_callback(f"FRP包下载完成: {package_path}")

            return package_path

        except Exception as e:
            raise Exception(f"下载FRP包失败: {str(e)}")

    def _upload_frp_to_server(self, package_path: str, install_path: str, progress_callback: Optional[Callable] = None):
        """
        上传FRP包到服务器

        Args:
            package_path: 本地包路径
            install_path: 安装路径
            progress_callback: 进度回调
        """
        try:
            # 创建临时目录
            temp_path = "/tmp/frp_install"

            # 确保远程临时目录存在
            self.ssh_manager.execute_command(f"mkdir -p {temp_path}")

            # 上传包文件
            remote_package_path = f"{temp_path}/frp.tar.gz"
            self.ssh_manager.upload_file(package_path, remote_package_path)

            if progress_callback:
                progress_callback("FRP包上传完成")

        except Exception as e:
            raise Exception(f"上传FRP包失败: {str(e)}")

    def _extract_and_install_frp(self, package_path: str, install_path: str, progress_callback: Optional[Callable] = None):
        """
        解压和安装FRP

        Args:
            package_path: 本地包路径
            install_path: 安装路径
            progress_callback: 进度回调
        """
        try:
            # 获取包文件名
            package_name = os.path.basename(package_path).replace('.tar.gz', '')

            # 在服务器上执行解压和安装命令
            commands = [
                f"mkdir -p {install_path}",
                f"cd /tmp/frp_install",
                f"tar -xzf frp.tar.gz",
                f"cp -r {package_name}/* {install_path}/",
                f"chmod +x {install_path}/frps",
                f"chmod +x {install_path}/frpc"
            ]

            for cmd in commands:
                exit_code, output, error = self.ssh_manager.execute_command(cmd)
                if exit_code != 0:
                    raise Exception(f"执行命令失败: {cmd}, 错误: {error}")

            if progress_callback:
                progress_callback("FRP解压和安装完成")

        except Exception as e:
            raise Exception(f"解压和安装FRP失败: {str(e)}")

    def _create_systemd_service(self, install_path: str, progress_callback: Optional[Callable] = None):
        """
        创建systemd服务文件

        Args:
            install_path: 安装路径
            progress_callback: 进度回调
        """
        try:
            # 创建frps服务文件
            frps_service_content = f"""[Unit]
Description=Frp Server Service
After=network.target

[Service]
Type=simple
User=root
Restart=on-failure
RestartSec=5s
ExecStart={install_path}/frps -c {install_path}/frps.ini
ExecReload=/bin/kill -s HUP $MAINPID
KillMode=mixed
StandardOutput=journal
StandardError=journal
SyslogIdentifier=frps

[Install]
WantedBy=multi-user.target"""

            # 创建frpc服务文件
            frpc_service_content = f"""[Unit]
Description=Frp Client Service
After=network.target

[Service]
Type=simple
User=root
Restart=on-failure
RestartSec=5s
ExecStart={install_path}/frpc -c {install_path}/frpc.ini
ExecReload=/bin/kill -s HUP $MAINPID
KillMode=mixed
StandardOutput=journal
StandardError=journal
SyslogIdentifier=frpc

[Install]
WantedBy=multi-user.target"""

            # 写入服务文件
            self._write_remote_file("/etc/systemd/system/frps.service", frps_service_content)
            self._write_remote_file("/etc/systemd/system/frpc.service", frpc_service_content)

            # 重新加载systemd
            self.ssh_manager.execute_command("systemctl daemon-reload")

            if progress_callback:
                progress_callback("Systemd服务创建完成")

        except Exception as e:
            raise Exception(f"创建系统服务失败: {str(e)}")

    def _write_remote_file(self, remote_path: str, content: str):
        """
        写入远程文件

        Args:
            remote_path: 远程文件路径
            content: 文件内容
        """
        try:
            # 创建临时文件
            with tempfile.NamedTemporaryFile(mode='w', delete=False) as f:
                f.write(content)
                temp_file = f.name

            # 上传文件
            self.ssh_manager.upload_file(temp_file, remote_path)

            # 删除临时文件
            os.unlink(temp_file)

        except Exception as e:
            raise Exception(f"写入远程文件失败: {str(e)}")

    def _set_permissions(self, install_path: str):
        """
        设置文件权限

        Args:
            install_path: 安装路径
        """
        try:
            commands = [
                f"chown -R root:root {install_path}",
                f"chmod +x {install_path}/frps",
                f"chmod +x {install_path}/frpc",
                f"chmod 644 {install_path}/frps.ini",
                f"chmod 644 {install_path}/frpc.ini"
            ]

            for cmd in commands:
                self.ssh_manager.execute_command(cmd)

        except Exception as e:
            raise Exception(f"设置权限失败: {str(e)}")

    def generate_server_config(self,
                             bind_port: int = 7000,
                             dashboard_port: int = 7500,
                             dashboard_user: str = "admin",
                             dashboard_password: str = "",
                             enable_dashboard: bool = True) -> str:
        """
        生成服务端配置

        Args:
            bind_port: 绑定端口
            dashboard_port: 仪表板端口
            dashboard_user: 仪表板用户名
            dashboard_password: 仪表板密码
            enable_dashboard: 是否启用仪表板

        Returns:
            str: 配置文件内容
        """
        config = "[common]\n"
        config += f"bind_port = {bind_port}\n"

        if enable_dashboard:
            config += "\n"
            config += "[dashboard]\n"
            config += f"dashboard_addr = 0.0.0.0\n"
            config += f"dashboard_port = {dashboard_port}\n"
            config += f"dashboard_user = {dashboard_user}\n"
            config += f"dashboard_pwd = {dashboard_password}\n"

        return config

    def generate_client_config(self,
                             server_addr: str,
                             server_port: int,
                             tunnels: list) -> str:
        """
        生成客户端配置

        Args:
            server_addr: 服务器地址
            server_port: 服务器端口
            tunnels: 穿透规则列表

        Returns:
            str: 配置文件内容
        """
        config = "[common]\n"
        config += f"server_addr = {server_addr}\n"
        config += f"server_port = {server_port}\n\n"

        for i, tunnel in enumerate(tunnels):
            tunnel_type = tunnel.get('type', 'tcp')
            local_ip = tunnel.get('local_ip', '127.0.0.1')
            local_port = tunnel.get('local_port', 22)
            remote_port = tunnel.get('remote_port', 2222 + i)
            custom_domains = tunnel.get('custom_domains', [])

            config += f"[{tunnel.get('name', f'tunnel_{i}')}]\n"
            config += f"type = {tunnel_type}\n"
            config += f"local_ip = {local_ip}\n"
            config += f"local_port = {local_port}\n"

            if tunnel_type in ['tcp', 'udp']:
                config += f"remote_port = {remote_port}\n"
            elif tunnel_type == 'http' or tunnel_type == 'https':
                if custom_domains:
                    config += f"custom_domains = {','.join(custom_domains)}\n"

            config += "\n"

        return config

    def install_config_on_server(self,
                                host: str,
                                port: int,
                                username: str,
                                config_content: str,
                                config_type: str = "server",
                                install_path: str = "/opt/frp",
                                password: Optional[str] = None,
                                key_path: Optional[str] = None) -> bool:
        """
        在服务器上安装配置文件

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            config_content: 配置文件内容
            config_type: 配置类型 ("server" 或 "client")
            install_path: 安装路径

        Returns:
            bool: 安装是否成功
        """
        try:
            # 连接到服务器
            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH连接失败")

            # 确定配置文件名
            config_filename = f"frp{'s' if config_type == 'server' else 'c'}.ini"
            config_path = os.path.join(install_path, config_filename)

            # 写入配置文件
            self._write_remote_file(config_path, config_content)

            # 设置权限
            self.ssh_manager.execute_command(f"chmod 644 {config_path}")

            return True

        except Exception as e:
            return False
        finally:
            self.ssh_manager.disconnect()