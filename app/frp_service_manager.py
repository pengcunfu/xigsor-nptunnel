from typing import Dict, Any, Optional, Callable, List
from ssh_manager import SSHManager

class FrpServiceManager:
    """FRP服务管理类"""

    def __init__(self):
        self.ssh_manager = SSHManager()

    def start_service(self,
                     host: str,
                     port: int,
                     username: str,
                     password: Optional[str] = None,
                     key_path: Optional[str] = None,
                     service_type: str = "server",
                     install_path: str = "/opt/frp",
                     progress_callback: Optional[Callable] = None) -> bool:
        """
        启动FRP服务

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            install_path: 安装路径
            progress_callback: 进度回调函数

        Returns:
            bool: 启动是否成功
        """
        try:
            if progress_callback:
                progress_callback("正在连接服务器...")

            # 连接到服务器
            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH连接失败")

            # 确定服务名
            service_name = f"frp{'s' if service_type == 'server' else 'c'}"

            if progress_callback:
                progress_callback(f"正在启动 {service_name} 服务...")

            # 启动服务
            exit_code, output, error = self.ssh_manager.execute_command(
                f"systemctl start {service_name}"
            )

            if exit_code != 0:
                # 尝试直接启动二进制文件
                if progress_callback:
                    progress_callback("systemd启动失败，尝试直接启动...")

                binary_path = f"{install_path}/frp{'s' if service_type == 'server' else 'c'}"
                config_path = f"{install_path}/frp{'s' if service_type == 'server' else 'c'}.ini"

                # 检查文件是否存在
                if not self.ssh_manager.file_exists(binary_path):
                    raise Exception(f"FRP二进制文件不存在: {binary_path}")

                if not self.ssh_manager.file_exists(config_path):
                    raise Exception(f"配置文件不存在: {config_path}")

                # 后台启动
                cmd = f"nohup {binary_path} -c {config_path} > /dev/null 2>&1 &"
                exit_code, output, error = self.ssh_manager.execute_command(cmd)

                if exit_code != 0:
                    raise Exception(f"直接启动失败: {error}")

            if progress_callback:
                progress_callback(f"{service_name} 服务启动成功")

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"启动服务失败: {str(e)}")
            return False
        finally:
            self.ssh_manager.disconnect()

    def stop_service(self,
                    host: str,
                    port: int,
                    username: str,
                    password: Optional[str] = None,
                    key_path: Optional[str] = None,
                    service_type: str = "server",
                    install_path: str = "/opt/frp",
                    progress_callback: Optional[Callable] = None) -> bool:
        """
        停止FRP服务

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            install_path: 安装路径
            progress_callback: 进度回调函数

        Returns:
            bool: 停止是否成功
        """
        try:
            if progress_callback:
                progress_callback("正在连接服务器...")

            # 连接到服务器
            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH连接失败")

            # 确定服务名
            service_name = f"frp{'s' if service_type == 'server' else 'c'}"

            if progress_callback:
                progress_callback(f"正在停止 {service_name} 服务...")

            # 停止systemd服务
            self.ssh_manager.execute_command(f"systemctl stop {service_name}")

            # 强制杀死可能的进程
            binary_name = f"frp{'s' if service_type == 'server' else 'c'}"
            self.ssh_manager.execute_command(f"pkill -f {binary_name}")

            if progress_callback:
                progress_callback(f"{service_name} 服务停止成功")

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"停止服务失败: {str(e)}")
            return False
        finally:
            self.ssh_manager.disconnect()

    def restart_service(self,
                       host: str,
                       port: int,
                       username: str,
                       password: Optional[str] = None,
                       key_path: Optional[str] = None,
                       service_type: str = "server",
                       install_path: str = "/opt/frp",
                       progress_callback: Optional[Callable] = None) -> bool:
        """
        重启FRP服务

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            install_path: 安装路径
            progress_callback: 进度回调函数

        Returns:
            bool: 重启是否成功
        """
        try:
            if progress_callback:
                progress_callback("正在重启服务...")

            # 先停止服务
            self.stop_service(host, port, username, password, key_path,
                            service_type, install_path, progress_callback)

            # 等待一段时间
            import time
            time.sleep(2)

            # 再启动服务
            result = self.start_service(host, port, username, password, key_path,
                                      service_type, install_path, progress_callback)

            return result

        except Exception as e:
            if progress_callback:
                progress_callback(f"重启服务失败: {str(e)}")
            return False

    def get_service_status(self,
                          host: str,
                          port: int,
                          username: str,
                          password: Optional[str] = None,
                          key_path: Optional[str] = None,
                          service_type: str = "server",
                          install_path: str = "/opt/frp") -> Dict[str, Any]:
        """
        获取FRP服务状态

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            install_path: 安装路径

        Returns:
            Dict[str, Any]: 服务状态信息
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

            # 确定服务名和进程名
            service_name = f"frp{'s' if service_type == 'server' else 'c'}"
            binary_name = f"frp{'s' if service_type == 'server' else 'c'}"

            status_info = {
                "service_name": service_name,
                "service_active": False,
                "process_running": False,
                "process_count": 0,
                "service_enabled": False,
                "last_error": None
            }

            # 检查systemd服务状态
            try:
                exit_code, output, error = self.ssh_manager.execute_command(
                    f"systemctl is-active {service_name}"
                )
                status_info["service_active"] = (exit_code == 0 and output.strip() == "active")
            except Exception:
                pass

            # 检查进程状态
            try:
                exit_code, output, error = self.ssh_manager.execute_command(
                    f"pgrep -f {binary_name} | wc -l"
                )
                if exit_code == 0:
                    status_info["process_count"] = int(output.strip())
                    status_info["process_running"] = (status_info["process_count"] > 0)
            except Exception:
                pass

            # 检查服务是否启用开机自启
            try:
                exit_code, output, error = self.ssh_manager.execute_command(
                    f"systemctl is-enabled {service_name}"
                )
                status_info["service_enabled"] = (exit_code == 0 and output.strip() == "enabled")
            except Exception:
                pass

            # 获取服务的详细状态信息
            try:
                exit_code, output, error = self.ssh_manager.execute_command(
                    f"systemctl status {service_name} --no-pager -l"
                )
                if exit_code == 0:
                    status_info["service_status"] = output
                else:
                    status_info["service_status"] = error
            except Exception:
                status_info["service_status"] = "无法获取服务状态"

            return status_info

        except Exception as e:
            return {
                "service_name": f"frp{'s' if service_type == 'server' else 'c'}",
                "service_active": False,
                "process_running": False,
                "process_count": 0,
                "service_enabled": False,
                "last_error": str(e),
                "service_status": "连接失败"
            }
        finally:
            self.ssh_manager.disconnect()

    def enable_service(self,
                      host: str,
                      port: int,
                      username: str,
                      password: Optional[str] = None,
                      key_path: Optional[str] = None,
                      service_type: str = "server",
                      progress_callback: Optional[Callable] = None) -> bool:
        """
        启用FRP服务开机自启

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            progress_callback: 进度回调函数

        Returns:
            bool: 启用是否成功
        """
        try:
            if progress_callback:
                progress_callback("正在连接服务器...")

            # 连接到服务器
            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH连接失败")

            service_name = f"frp{'s' if service_type == 'server' else 'c'}"

            if progress_callback:
                progress_callback(f"正在启用 {service_name} 服务开机自启...")

            # 启用服务
            exit_code, output, error = self.ssh_manager.execute_command(
                f"systemctl enable {service_name}"
            )

            if exit_code != 0:
                raise Exception(f"启用服务失败: {error}")

            if progress_callback:
                progress_callback(f"{service_name} 服务已启用开机自启")

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"启用服务失败: {str(e)}")
            return False
        finally:
            self.ssh_manager.disconnect()

    def disable_service(self,
                       host: str,
                       port: int,
                       username: str,
                       password: Optional[str] = None,
                       key_path: Optional[str] = None,
                       service_type: str = "server",
                       progress_callback: Optional[Callable] = None) -> bool:
        """
        禁用FRP服务开机自启

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            progress_callback: 进度回调函数

        Returns:
            bool: 禁用是否成功
        """
        try:
            if progress_callback:
                progress_callback("正在连接服务器...")

            # 连接到服务器
            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH连接失败")

            service_name = f"frp{'s' if service_type == 'server' else 'c'}"

            if progress_callback:
                progress_callback(f"正在禁用 {service_name} 服务开机自启...")

            # 禁用服务
            exit_code, output, error = self.ssh_manager.execute_command(
                f"systemctl disable {service_name}"
            )

            if exit_code != 0:
                raise Exception(f"禁用服务失败: {error}")

            if progress_callback:
                progress_callback(f"{service_name} 服务已禁用开机自启")

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"禁用服务失败: {str(e)}")
            return False
        finally:
            self.ssh_manager.disconnect()

    def get_service_logs(self,
                        host: str,
                         port: int,
                         username: str,
                         password: Optional[str] = None,
                         key_path: Optional[str] = None,
                         service_type: str = "server",
                         lines: int = 100) -> str:
        """
        获取FRP服务日志

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            service_type: 服务类型 ("server" 或 "client")
            lines: 获取的日志行数

        Returns:
            str: 日志内容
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

            service_name = f"frp{'s' if service_type == 'server' else 'c'}"

            # 获取systemd日志
            exit_code, output, error = self.ssh_manager.execute_command(
                f"journalctl -u {service_name} --no-pager -n {lines}"
            )

            if exit_code != 0:
                return f"获取日志失败: {error}"

            return output

        except Exception as e:
            return f"获取日志失败: {str(e)}"
        finally:
            self.ssh_manager.disconnect()

    def install_uninstall_service(self,
                                host: str,
                                port: int,
                                username: str,
                                password: Optional[str] = None,
                                key_path: Optional[str] = None,
                                install_path: str = "/opt/frp",
                                progress_callback: Optional[Callable] = None) -> bool:
        """
        卸载FRP服务

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码(可选)
            key_path: SSH私钥路径(可选)
            install_path: 安装路径
            progress_callback: 进度回调函数

        Returns:
            bool: 卸载是否成功
        """
        try:
            if progress_callback:
                progress_callback("正在卸载FRP服务...")

            # 连接到服务器
            if key_path:
                if not self.ssh_manager.connect_with_key(host, port, username, key_path, password):
                    raise Exception("SSH连接失败")
            else:
                if not password:
                    raise Exception("密码或SSH密钥必须提供其中一个")
                if not self.ssh_manager.connect_with_password(host, port, username, password):
                    raise Exception("SSH连接失败")

            # 停止并禁用服务
            services = ["frps", "frpc"]
            for service in services:
                if progress_callback:
                    progress_callback(f"正在停止 {service} 服务...")

                self.ssh_manager.execute_command(f"systemctl stop {service}")
                self.ssh_manager.execute_command(f"systemctl disable {service}")

            # 删除systemd服务文件
            if progress_callback:
                progress_callback("正在删除systemd服务文件...")

            self.ssh_manager.execute_command("rm -f /etc/systemd/system/frps.service")
            self.ssh_manager.execute_command("rm -f /etc/systemd/system/frpc.service")
            self.ssh_manager.execute_command("systemctl daemon-reload")

            # 删除安装目录
            if progress_callback:
                progress_callback("正在删除FRP安装目录...")

            self.ssh_manager.execute_command(f"rm -rf {install_path}")

            if progress_callback:
                progress_callback("FRP服务卸载完成")

            return True

        except Exception as e:
            if progress_callback:
                progress_callback(f"卸载失败: {str(e)}")
            return False
        finally:
            self.ssh_manager.disconnect()