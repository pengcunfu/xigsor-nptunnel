"""
FRP部署管理器

负责将FRP部署到远程Linux服务器
"""

import os
import tempfile
from pathlib import Path
from typing import Dict, Optional, Callable


class FrpDeploymentManager:
    """FRP部署管理器 - 负责远程Linux服务器部署"""

    def __init__(self, resource_manager):
        """
        初始化部署管理器

        Args:
            resource_manager: 资源管理器实例
        """
        self.resource_manager = resource_manager

    def deploy_to_remote_server(self,
                                ssh_manager,
                                ssh_config: Dict,
                                platform: str = 'linux',
                                arch: str = 'amd64',
                                install_path: str = '/opt/frp',
                                progress_callback: Optional[Callable] = None) -> tuple[bool, str]:
        """
        部署FRP到远程服务器

        Args:
            ssh_manager: SSH管理器实例
            ssh_config: SSH配置
            platform: 目标平台
            arch: 目标架构
            install_path: 安装路径
            progress_callback: 进度回调函数

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            if progress_callback:
                progress_callback("开始部署FRP到远程服务器...")

            # 获取本地FRP路径
            frp_dir = self.resource_manager.get_frp_path(platform, arch)
            if not frp_dir:
                return False, f"不支持的平台或架构: {platform}_{arch}"

            if progress_callback:
                progress_callback(f"找到FRP文件: {frp_dir}")

            # 连接SSH
            if not self._connect_ssh(ssh_manager, ssh_config, progress_callback):
                return False, "SSH连接失败"

            try:
                # 创建安装目录
                if progress_callback:
                    progress_callback(f"创建安装目录: {install_path}")

                ssh_manager.execute_command(f"mkdir -p {install_path}")

                # 上传FRP文件
                if progress_callback:
                    progress_callback("上传FRP可执行文件...")

                if not self.upload_frp_binary(
                    ssh_manager,
                    frp_dir,
                    install_path,
                    progress_callback
                ):
                    return False, "上传FRP文件失败"

                # 设置执行权限
                if progress_callback:
                    progress_callback("设置文件权限...")

                ssh_manager.execute_command(f"chmod +x {install_path}/frpc")
                ssh_manager.execute_command(f"chmod +x {install_path}/frps")

                # 安装systemd服务（可选）
                if progress_callback:
                    progress_callback("配置systemd服务...")

                if not self.install_systemd_service(
                    ssh_manager,
                    install_path,
                    progress_callback
                ):
                    return False, "安装systemd服务失败"

                if progress_callback:
                    progress_callback("FRP部署完成!")

                return True, "FRP部署成功"

            finally:
                ssh_manager.disconnect()

        except Exception as e:
            return False, f"部署异常: {str(e)}"

    def _connect_ssh(self,
                    ssh_manager,
                    ssh_config: Dict,
                    progress_callback: Optional[Callable] = None) -> bool:
        """连接SSH"""
        try:
            if progress_callback:
                progress_callback(f"连接到服务器 {ssh_config.get('host')}...")

            if ssh_config.get("use_key"):
                result = ssh_manager.connect_with_key(
                    ssh_config.get("host"),
                    ssh_config.get("port", 22),
                    ssh_config.get("username"),
                    ssh_config.get("key_path"),
                    ssh_config.get("password")
                )
            else:
                result = ssh_manager.connect_with_password(
                    ssh_config.get("host"),
                    ssh_config.get("port", 22),
                    ssh_config.get("username"),
                    ssh_config.get("password")
                )

            return result

        except Exception as e:
            if progress_callback:
                progress_callback(f"SSH连接失败: {str(e)}")
            return False

    def upload_frp_binary(self,
                         ssh_manager,
                         source_dir: Path,
                         remote_path: str,
                         progress_callback: Optional[Callable] = None) -> bool:
        """
        上传FRP二进制文件到远程服务器

        Args:
            ssh_manager: SSH管理器
            source_dir: 源FRP目录
            remote_path: 远程安装路径
            progress_callback: 进度回调

        Returns:
            bool: 是否成功
        """
        try:
            # 需要上传的文件
            files_to_upload = ['frpc', 'frps']  # Linux版本没有.exe后缀
            if source_dir.name.startswith('windows'):
                files_to_upload = ['frpc.exe', 'frps.exe']

            # 上传每个文件
            for file_name in files_to_upload:
                source_file = source_dir / file_name
                if not source_file.exists():
                    if progress_callback:
                        progress_callback(f"文件不存在: {file_name}")
                    continue

                if progress_callback:
                    progress_callback(f"上传 {file_name}...")

                remote_file = os.path.join(remote_path, file_name)
                if not ssh_manager.upload_file(str(source_file), remote_file):
                    return False

            # 上传配置文件模板
            config_files = ['frpc.toml', 'frps.toml']
            for config_file in config_files:
                source_file = source_dir / config_file
                if source_file.exists():
                    remote_file = os.path.join(remote_path, config_file)
                    ssh_manager.upload_file(str(source_file), remote_file)

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"上传文件失败: {str(e)}")
            return False

    def install_systemd_service(self,
                                ssh_manager,
                                install_path: str,
                                progress_callback: Optional[Callable] = None) -> bool:
        """
        安装systemd服务配置

        Args:
            ssh_manager: SSH管理器
            install_path: 安装路径
            progress_callback: 进度回调

        Returns:
            bool: 是否成功
        """
        try:
            # 创建systemd服务文件
            services = {
                'frps': {
                    'description': 'Frp Server Service',
                    'executable': 'frps',
                    'config': 'frps.toml'
                },
                'frpc': {
                    'description': 'Frp Client Service',
                    'executable': 'frpc',
                    'config': 'frpc.toml'
                }
            }

            for service_name, config in services.items():
                # 创建服务文件内容
                service_content = f"""[Unit]
Description={config['description']}
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory={install_path}
ExecStart={install_path}/{config['executable']} -c {install_path}/{config['config']}
Restart=on-failure
RestartSec=5s

[Install]
WantedBy=multi-user.target
"""

                # 上传服务文件
                service_file_path = f"/etc/systemd/system/{service_name}.service"

                # 创建临时文件
                with tempfile.NamedTemporaryFile(mode='w', delete=False, suffix='.service') as f:
                    f.write(service_content)
                    temp_file = f.name

                try:
                    # 上传服务文件（使用sudo）
                    ssh_manager.execute_command(f'cat > {service_file_path} << \'EOF\'')
                    ssh_manager.execute_command(service_content, input_data=service_content)
                    ssh_manager.execute_command('EOF')

                    # 重新加载systemd
                    ssh_manager.execute_command('systemctl daemon-reload')

                    if progress_callback:
                        progress_callback(f"systemd服务 {service_name} 配置完成")

                finally:
                    # 删除临时文件
                    os.unlink(temp_file)

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"安装systemd服务失败: {str(e)}")
            return False

    def check_remote_frp_status(self,
                                ssh_manager,
                                ssh_config: Dict,
                                install_path: str = '/opt/frp') -> Dict:
        """
        检查远程FRP状态

        Args:
            ssh_manager: SSH管理器
            ssh_config: SSH配置
            install_path: 安装路径

        Returns:
            Dict: FRP状态信息
        """
        status = {
            'installed': False,
            'frps_running': False,
            'frpc_running': False,
            'frps_enabled': False,
            'frpc_enabled': False,
            'version': '',
            'error': ''
        }

        try:
            # 连接SSH
            if not self._connect_ssh(ssh_manager, ssh_config, None):
                status['error'] = 'SSH连接失败'
                return status

            try:
                # 检查是否安装
                result = ssh_manager.execute_command(f"test -f {install_path}/frpc && echo 'installed'")
                if 'installed' in result.get('stdout', ''):
                    status['installed'] = True

                if not status['installed']:
                    return status

                # 获取版本
                result = ssh_manager.execute_command(f"{install_path}/frpc --version")
                version_output = result.get('stdout', '')
                if version_output:
                    status['version'] = version_output.strip()

                # 检查systemd服务状态
                for service in ['frps', 'frpc']:
                    result = ssh_manager.execute_command(f"systemctl is-active {service}")
                    is_active = result.get('stdout', '').strip() == 'active'

                    result = ssh_manager.execute_command(f"systemctl is-enabled {service}")
                    is_enabled = result.get('stdout', '').strip() == 'enabled'

                    if service == 'frps':
                        status['frps_running'] = is_active
                        status['frps_enabled'] = is_enabled
                    else:
                        status['frpc_running'] = is_active
                        status['frpc_enabled'] = is_enabled

                return status

            finally:
                ssh_manager.disconnect()

        except Exception as e:
            status['error'] = str(e)
            return status

    def uninstall_remote_frp(self,
                             ssh_manager,
                             ssh_config: Dict,
                             install_path: str = '/opt/frp',
                             progress_callback: Optional[Callable] = None) -> tuple[bool, str]:
        """
        从远程服务器卸载FRP

        Args:
            ssh_manager: SSH管理器
            ssh_config: SSH配置
            install_path: 安装路径
            progress_callback: 进度回调

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            if progress_callback:
                progress_callback("开始卸载FRP...")

            # 连接SSH
            if not self._connect_ssh(ssh_manager, ssh_config, progress_callback):
                return False, "SSH连接失败"

            try:
                # 停止服务
                if progress_callback:
                    progress_callback("停止systemd服务...")

                ssh_manager.execute_command('systemctl stop frps')
                ssh_manager.execute_command('systemctl stop frpc')

                # 禁用服务
                ssh_manager.execute_command('systemctl disable frps')
                ssh_manager.execute_command('systemctl disable frpc')

                # 删除服务文件
                ssh_manager.execute_command('rm -f /etc/systemd/system/frps.service')
                ssh_manager.execute_command('rm -f /etc/systemd/system/frpc.service')

                # 重新加载systemd
                ssh_manager.execute_command('systemctl daemon-reload')

                # 删除安装目录
                if progress_callback:
                    progress_callback(f"删除安装目录: {install_path}")

                ssh_manager.execute_command(f'rm -rf {install_path}')

                if progress_callback:
                    progress_callback("FRP卸载完成!")

                return True, "FRP卸载成功"

            finally:
                ssh_manager.disconnect()

        except Exception as e:
            return False, f"卸载异常: {str(e)}"
