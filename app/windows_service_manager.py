"""
Windows服务管理器

使用NSSM管理Windows服务（常驻模式）
用于管理长期运行的FRP客户端服务
"""

import subprocess
import os
from pathlib import Path
from typing import List, Optional, Dict


class WindowsServiceManager:
    """Windows服务管理器 - 使用NSSM管理Windows服务（常驻模式）

    用于管理长期运行的FRP客户端服务：
    - 开机自动启动
    - 进程崩溃自动重启
    - 独立于用户会话运行
    - 需要管理员权限
    """

    def __init__(self, nssm_path: Optional[Path] = None):
        """
        初始化服务管理器

        Args:
            nssm_path: NSSM可执行文件路径，如果为None则自动查找
        """
        self.nssm_path = nssm_path
        self._ensure_nssm_path()

    def _ensure_nssm_path(self):
        """确保NSSM路径可用"""
        if self.nssm_path is None:
            # 尝试从resources目录查找
            from resource_manager import FrpResourceManager
            resource_mgr = FrpResourceManager()
            self.nssm_path = resource_mgr.get_nssm_path()

        if self.nssm_path and not Path(self.nssm_path).exists():
            self.nssm_path = None

    def _run_nssm_command(self, args: List[str]) -> tuple[bool, str]:
        """
        运行NSSM命令

        Args:
            args: 命令参数列表

        Returns:
            tuple[bool, str]: (是否成功, 输出信息)
        """
        if not self.nssm_path:
            return False, "NSSM可执行文件未找到"

        if not Path(self.nssm_path).exists():
            return False, f"NSSM文件不存在: {self.nssm_path}"

        try:
            cmd = [str(self.nssm_path)] + args
            result = subprocess.run(
                cmd,
                capture_output=True,
                text=True,
                timeout=30
            )

            # NSSM返回0表示成功
            success = result.returncode == 0
            output = result.stdout + result.stderr

            return success, output

        except subprocess.TimeoutExpired:
            return False, "命令执行超时"
        except Exception as e:
            return False, f"执行命令失败: {str(e)}"

    def install_service(self,
                       service_name: str,
                       display_name: str,
                       executable_path: str,
                       config_path: str,
                       args: Optional[List[str]] = None,
                       description: str = "") -> tuple[bool, str]:
        """
        安装Windows服务

        Args:
            service_name: 服务名称（英文，无空格）
            display_name: 服务显示名称
            executable_path: 可执行文件路径
            config_path: 配置文件路径
            args: 额外的命令行参数
            description: 服务描述

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            # 检查可执行文件是否存在
            if not Path(executable_path).exists():
                return False, f"可执行文件不存在: {executable_path}"

            # 检查配置文件是否存在
            if not Path(config_path).exists():
                return False, f"配置文件不存在: {config_path}"

            # 构建命令参数
            app_params = [f"-c", config_path]
            if args:
                app_params.extend(args)

            # 安装服务
            success, output = self._run_nssm_command([
                'install', service_name, executable_path
            ] + app_params)

            if not success:
                return False, f"安装服务失败: {output}"

            # 设置显示名称
            if display_name:
                self._run_nssm_command(['set', service_name, 'DisplayName', display_name])

            # 设置描述
            if description:
                self._run_nssm_command(['set', service_name, 'Description', description])

            # 设置应用目录
            app_dir = str(Path(executable_path).parent)
            self._run_nssm_command(['set', service_name, 'AppDirectory', app_dir])

            # 设置输出日志（可选）
            log_dir = Path(app_dir) / 'logs'
            log_dir.mkdir(exist_ok=True)

            stdout_path = str(log_dir / f"{service_name}_stdout.log")
            stderr_path = str(log_dir / f"{service_name}_stderr.log")

            self._run_nssm_command(['set', service_name, 'AppStdout', stdout_path])
            self._run_nssm_command(['set', service_name, 'AppStderr', stderr_path])

            # 设置应用重启延迟（崩溃后5秒重启）
            self._run_nssm_command(['set', service_name, 'AppRestartDelay', '5000'])

            # 设置应用停止超时
            self._run_nssm_command(['set', service_name, 'AppStopMethodSkip', '0'])  # 不跳过任何停止方法
            self._run_nssm_command(['set', service_name, 'AppStopTimeout', '10000'])  # 10秒超时

            return True, f"服务 '{service_name}' 安装成功"

        except Exception as e:
            return False, f"安装服务异常: {str(e)}"

    def uninstall_service(self, service_name: str) -> tuple[bool, str]:
        """
        卸载Windows服务

        Args:
            service_name: 服务名称

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            # 先停止服务
            self.stop_service(service_name)

            # 等待服务停止
            import time
            time.sleep(2)

            # 卸载服务
            success, output = self._run_nssm_command(['remove', service_name, 'confirm'])

            if success:
                return True, f"服务 '{service_name}' 卸载成功"
            else:
                return False, f"卸载服务失败: {output}"

        except Exception as e:
            return False, f"卸载服务异常: {str(e)}"

    def start_service(self, service_name: str) -> tuple[bool, str]:
        """
        启动Windows服务

        Args:
            service_name: 服务名称

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            success, output = self._run_nssm_command(['start', service_name])

            if success:
                return True, f"服务 '{service_name}' 启动成功"
            else:
                return False, f"启动服务失败: {output}"

        except Exception as e:
            return False, f"启动服务异常: {str(e)}"

    def stop_service(self, service_name: str) -> tuple[bool, str]:
        """
        停止Windows服务

        Args:
            service_name: 服务名称

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            success, output = self._run_nssm_command(['stop', service_name])

            if success:
                return True, f"服务 '{service_name}' 停止成功"
            else:
                return False, f"停止服务失败: {output}"

        except Exception as e:
            return False, f"停止服务异常: {str(e)}"

    def restart_service(self, service_name: str) -> tuple[bool, str]:
        """
        重启Windows服务

        Args:
            service_name: 服务名称

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            success, output = self._run_nssm_command(['restart', service_name])

            if success:
                return True, f"服务 '{service_name}' 重启成功"
            else:
                return False, f"重启服务失败: {output}"

        except Exception as e:
            return False, f"重启服务异常: {str(e)}"

    def get_service_status(self, service_name: str) -> Dict:
        """
        获取服务状态

        Args:
            service_name: 服务名称

        Returns:
            Dict: 服务状态信息
        """
        try:
            # 使用sc query命令查询服务状态
            result = subprocess.run(
                ['sc', 'query', service_name],
                capture_output=True,
                text=True,
                timeout=10
            )

            output = result.stdout

            status = {
                'service_name': service_name,
                'exists': False,
                'running': False,
                'status': 'UNKNOWN',
                'state': 'STOPPED'
            }

            if result.returncode == 0:
                status['exists'] = True

                # 解析状态
                if 'RUNNING' in output:
                    status['running'] = True
                    status['status'] = 'RUNNING'
                    status['state'] = 'RUNNING'
                elif 'STOPPED' in output:
                    status['running'] = False
                    status['status'] = 'STOPPED'
                    status['state'] = 'STOPPED'
                elif 'PAUSED' in output:
                    status['running'] = False
                    status['status'] = 'PAUSED'
                    status['state'] = 'PAUSED'
                elif 'START_PENDING' in output:
                    status['running'] = False
                    status['status'] = 'START_PENDING'
                    status['state'] = 'STARTING'
                elif 'STOP_PENDING' in output:
                    status['running'] = False
                    status['status'] = 'STOP_PENDING'
                    status['state'] = 'STOPPING'

            return status

        except Exception as e:
            return {
                'service_name': service_name,
                'exists': False,
                'running': False,
                'status': 'ERROR',
                'state': 'ERROR',
                'error': str(e)
            }

    def service_exists(self, service_name: str) -> bool:
        """
        检查服务是否存在

        Args:
            service_name: 服务名称

        Returns:
            bool: 服务是否存在
        """
        status = self.get_service_status(service_name)
        return status['exists']

    def configure_auto_start(self, service_name: str, enabled: bool) -> bool:
        """
        配置服务开机自启

        Args:
            service_name: 服务名称
            enabled: 是否启用自动启动

        Returns:
            bool: 是否成功
        """
        try:
            success, _ = self._run_nssm_command([
                'set', service_name, 'Start', 'SERVICE_AUTO_START' if enabled else 'SERVICE_DEMAND_START'
            ])
            return success
        except Exception:
            return False

    def get_service_info(self, service_name: str) -> Optional[Dict]:
        """
        获取服务详细信息

        Args:
            service_name: 服务名称

        Returns:
            Dict: 服务信息，如果服务不存在则返回None
        """
        try:
            result = subprocess.run(
                ['sc', 'qc', service_name],
                capture_output=True,
                text=True,
                timeout=10
            )

            if result.returncode != 0:
                return None

            info = {
                'service_name': service_name,
                'display_name': '',
                'binary_path': '',
                'start_type': '',
                'service_type': ''
            }

            for line in result.stdout.split('\n'):
                line = line.strip()
                if 'BINARY_PATH_NAME' in line:
                    info['binary_path'] = line.split(':', 1)[1].strip() if ':' in line else ''
                elif 'DISPLAY_NAME' in line:
                    info['display_name'] = line.split(':', 1)[1].strip() if ':' in line else ''
                elif 'START_TYPE' in line:
                    info['start_type'] = line.split(':', 1)[1].strip() if ':' in line else ''
                elif 'TYPE' in line and 'KERNEL' not in line:
                    info['service_type'] = line.split(':', 1)[1].strip() if ':' in line else ''

            return info

        except Exception:
            return None

    def list_services(self, filter_name: str = "") -> List[Dict]:
        """
        列出所有服务（可按名称过滤）

        Args:
            filter_name: 过滤名称（只显示包含此名称的服务）

        Returns:
            List[Dict]: 服务列表
        """
        try:
            cmd = ['sc', 'query', 'type=', 'service']
            result = subprocess.run(
                cmd,
                capture_output=True,
                text=True,
                timeout=30
            )

            services = []
            for line in result.stdout.split('\n'):
                line = line.strip()
                if 'SERVICE_NAME' in line:
                    service_name = line.split(':', 1)[1].strip() if ':' in line else ''

                    if filter_name and filter_name.lower() not in service_name.lower():
                        continue

                    status = self.get_service_status(service_name)
                    services.append(status)

            return services

        except Exception:
            return []
