import paramiko
import os
import stat
from typing import Optional, Tuple, List

class SSHManager:
    """SSH连接管理类"""

    def __init__(self):
        self.client: Optional[paramiko.SSHClient] = None
        self.sftp_client: Optional[paramiko.SFTPClient] = None

    def connect_with_password(self, host: str, port: int, username: str, password: str) -> bool:
        """
        使用密码连接SSH服务器

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            password: 密码

        Returns:
            bool: 连接是否成功
        """
        try:
            self.client = paramiko.SSHClient()
            self.client.set_missing_host_key_policy(paramiko.AutoAddPolicy())
            self.client.connect(hostname=host, port=port, username=username, password=password, timeout=10)

            # 创建SFTP客户端
            self.sftp_client = self.client.open_sftp()

            return True

        except Exception as e:
            self.disconnect()
            raise Exception(f"SSH连接失败: {str(e)}")

    def connect_with_key(self, host: str, port: int, username: str, key_path: str, password: Optional[str] = None) -> bool:
        """
        使用SSH密钥连接服务器

        Args:
            host: 主机地址
            port: 端口号
            username: 用户名
            key_path: 私钥文件路径
            password: 私钥密码(可选)

        Returns:
            bool: 连接是否成功
        """
        try:
            if not os.path.exists(key_path):
                raise Exception(f"私钥文件不存在: {key_path}")

            # 检查文件权限
            file_stat = os.stat(key_path)
            if file_stat.st_mode & 0o077 != 0:
                raise Exception(f"私钥文件权限过于宽松，建议设置为600: {key_path}")

            private_key = paramiko.RSAKey.from_private_key_file(key_path, password=password)

            self.client = paramiko.SSHClient()
            self.client.set_missing_host_key_policy(paramiko.AutoAddPolicy())
            self.client.connect(hostname=host, port=port, username=username, pkey=private_key, timeout=10)

            # 创建SFTP客户端
            self.sftp_client = self.client.open_sftp()

            return True

        except Exception as e:
            self.disconnect()
            raise Exception(f"SSH密钥连接失败: {str(e)}")

    def test_connection_with_password(self, host: str, port: int, username: str, password: str) -> bool:
        """
        测试密码连接

        Returns:
            bool: 连接是否成功
        """
        try:
            result = self.connect_with_password(host, port, username, password)
            if result:
                self.disconnect()
            return result
        except Exception:
            return False

    def test_connection_with_key(self, host: str, port: int, username: str, key_path: str, password: Optional[str] = None) -> bool:
        """
        测试密钥连接

        Returns:
            bool: 连接是否成功
        """
        try:
            result = self.connect_with_key(host, port, username, key_path, password)
            if result:
                self.disconnect()
            return result
        except Exception:
            return False

    def execute_command(self, command: str, timeout: int = 30) -> Tuple[int, str, str]:
        """
        执行远程命令

        Args:
            command: 要执行的命令
            timeout: 超时时间(秒)

        Returns:
            Tuple[int, str, str]: (退出码, 标准输出, 标准错误)
        """
        if not self.client:
            raise Exception("SSH客户端未连接")

        try:
            stdin, stdout, stderr = self.client.exec_command(command, timeout=timeout)
            exit_code = stdout.channel.recv_exit_status()

            output = stdout.read().decode('utf-8', errors='ignore').strip()
            error = stderr.read().decode('utf-8', errors='ignore').strip()

            return exit_code, output, error

        except Exception as e:
            raise Exception(f"执行命令失败: {str(e)}")

    def upload_file(self, local_path: str, remote_path: str, callback=None) -> bool:
        """
        上传文件到远程服务器

        Args:
            local_path: 本地文件路径
            remote_path: 远程文件路径
            callback: 上传进度回调函数

        Returns:
            bool: 上传是否成功
        """
        if not self.sftp_client:
            raise Exception("SFTP客户端未连接")

        try:
            # 确保远程目录存在
            remote_dir = os.path.dirname(remote_path)
            if remote_dir:
                self._ensure_remote_directory(remote_dir)

            # 上传文件
            self.sftp_client.put(local_path, remote_path, callback=callback)

            # 设置文件权限
            self.sftp_client.chmod(remote_path, 0o644)

            return True

        except Exception as e:
            raise Exception(f"文件上传失败: {str(e)}")

    def upload_directory(self, local_dir: str, remote_dir: str, exclude_files: List[str] = None) -> bool:
        """
        递归上传目录到远程服务器

        Args:
            local_dir: 本地目录路径
            remote_dir: 远程目录路径
            exclude_files: 要排除的文件列表

        Returns:
            bool: 上传是否成功
        """
        if not self.sftp_client:
            raise Exception("SFTP客户端未连接")

        try:
            exclude_files = exclude_files or []

            # 确保远程目录存在
            self._ensure_remote_directory(remote_dir)

            for item in os.listdir(local_dir):
                local_path = os.path.join(local_dir, item)

                # 跳过排除的文件
                if item in exclude_files:
                    continue

                remote_path = f"{remote_dir}/{item}"

                if os.path.isdir(local_path):
                    # 递归上传子目录
                    self.upload_directory(local_path, remote_path, exclude_files)
                else:
                    # 上传文件
                    self.sftp_client.put(local_path, remote_path)
                    self.sftp_client.chmod(remote_path, 0o644)

            return True

        except Exception as e:
            raise Exception(f"目录上传失败: {str(e)}")

    def download_file(self, remote_path: str, local_path: str, callback=None) -> bool:
        """
        从远程服务器下载文件

        Args:
            remote_path: 远程文件路径
            local_path: 本地文件路径
            callback: 下载进度回调函数

        Returns:
            bool: 下载是否成功
        """
        if not self.sftp_client:
            raise Exception("SFTP客户端未连接")

        try:
            # 确保本地目录存在
            local_dir = os.path.dirname(local_path)
            if local_dir:
                os.makedirs(local_dir, exist_ok=True)

            # 下载文件
            self.sftp_client.get(remote_path, local_path, callback=callback)

            return True

        except Exception as e:
            raise Exception(f"文件下载失败: {str(e)}")

    def file_exists(self, remote_path: str) -> bool:
        """
        检查远程文件是否存在

        Args:
            remote_path: 远程文件路径

        Returns:
            bool: 文件是否存在
        """
        if not self.sftp_client:
            raise Exception("SFTP客户端未连接")

        try:
            self.sftp_client.stat(remote_path)
            return True
        except FileNotFoundError:
            return False
        except Exception:
            return False

    def create_remote_directory(self, remote_path: str, mode: int = 0o755) -> bool:
        """
        创建远程目录

        Args:
            remote_path: 远程目录路径
            mode: 目录权限

        Returns:
            bool: 创建是否成功
        """
        if not self.sftp_client:
            raise Exception("SFTP客户端未连接")

        try:
            self.sftp_client.mkdir(remote_path)
            self.sftp_client.chmod(remote_path, mode)
            return True
        except Exception as e:
            raise Exception(f"创建远程目录失败: {str(e)}")

    def get_system_info(self) -> dict:
        """
        获取远程系统信息

        Returns:
            dict: 系统信息字典
        """
        try:
            # 获取操作系统信息
            exit_code, uname_output, _ = self.execute_command("uname -a")
            if exit_code != 0:
                raise Exception("无法获取系统信息")

            # 获取架构信息
            exit_code, arch_output, _ = self.execute_command("uname -m")
            if exit_code != 0:
                arch_output = "unknown"

            # 获取发行版信息
            exit_code, os_release, _ = self.execute_command("cat /etc/os-release | grep PRETTY_NAME | cut -d'=' -f2 | tr -d '\"'")
            if exit_code != 0:
                os_release = "Unknown Linux"

            return {
                "uname": uname_output,
                "arch": arch_output,
                "os_release": os_release,
                "is_linux": True
            }

        except Exception as e:
            raise Exception(f"获取系统信息失败: {str(e)}")

    def _ensure_remote_directory(self, remote_path: str):
        """
        确保远程目录存在，递归创建

        Args:
            remote_path: 远程目录路径
        """
        if not self.sftp_client:
            return

        parts = remote_path.split('/')
        current_path = ''

        for part in parts:
            if part:
                current_path += f'/{part}'
                try:
                    self.sftp_client.stat(current_path)
                except FileNotFoundError:
                    try:
                        self.sftp_client.mkdir(current_path)
                        self.sftp_client.chmod(current_path, 0o755)
                    except Exception:
                        pass  # 忽略创建失败，可能权限不足

    def is_connected(self) -> bool:
        """
        检查是否已连接

        Returns:
            bool: 是否已连接
        """
        if not self.client:
            return False

        try:
            # 发送一个简单的命令测试连接
            transport = self.client.get_transport()
            if transport and transport.is_active():
                return True
            else:
                return False
        except Exception:
            return False

    def disconnect(self):
        """断开SSH连接"""
        if self.sftp_client:
            try:
                self.sftp_client.close()
            except Exception:
                pass
            self.sftp_client = None

        if self.client:
            try:
                self.client.close()
            except Exception:
                pass
            self.client = None

    def __del__(self):
        """析构函数，确保连接被正确关闭"""
        self.disconnect()