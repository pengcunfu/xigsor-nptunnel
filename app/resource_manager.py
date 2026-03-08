"""
FRP资源文件管理器

负责管理程序内置的FRP二进制文件和配置模板
"""

import os
from pathlib import Path
from typing import List, Optional


class FrpResourceManager:
    """FRP资源文件管理器"""

    def __init__(self):
        # 获取resources目录路径
        self.resources_dir = Path(__file__).parent.parent / "resources"
        self._frp_version = "0.67.0"
        self._available_platforms = []

    def get_frp_version(self) -> str:
        """获取FRP版本号"""
        return self._frp_version

    def get_resources_dir(self) -> Path:
        """获取resources目录路径"""
        return self.resources_dir

    def get_available_platforms(self) -> List[str]:
        """
        获取可用的FRP平台列表

        Returns:
            List[str]: 平台列表，例如 ['windows_amd64', 'linux_amd64']
        """
        if not self._available_platforms:
            frp_pattern = f"frp_{self._frp_version}_*"
            if self.resources_dir.exists():
                for item in self.resources_dir.glob(frp_pattern):
                    if item.is_dir():
                        # 提取平台部分，例如 frp_0.67.0_windows_amd64 -> windows_amd64
                        platform = item.name.replace(f"frp_{self._frp_version}_", "")
                        self._available_platforms.append(platform)

        return sorted(self._available_platforms)

    def get_frp_path(self, platform: str, arch: str = "amd64") -> Optional[Path]:
        """
        获取指定平台的FRP目录路径

        Args:
            platform: 平台类型，例如 'windows', 'linux'
            arch: 架构类型，例如 'amd64', 'arm64'

        Returns:
            Path: FRP目录路径，如果不存在则返回None
        """
        platform_arch = f"{platform}_{arch}"
        frp_dir = self.resources_dir / f"frp_{self._frp_version}_{platform_arch}"

        if frp_dir.exists() and frp_dir.is_dir():
            return frp_dir

        return None

    def get_frp_executable(self, platform: str, arch: str = "amd64", service_type: str = "client") -> Optional[Path]:
        """
        获取FRP可执行文件路径

        Args:
            platform: 平台类型，例如 'windows', 'linux'
            arch: 架构类型，例如 'amd64', 'arm64'
            service_type: 服务类型，'client' 或 'server'

        Returns:
            Path: 可执行文件路径，如果不存在则返回None
        """
        frp_dir = self.get_frp_path(platform, arch)
        if not frp_dir:
            return None

        # Windows平台使用.exe扩展名
        exe_name = f"frp{'c' if service_type == 'client' else 's'}"
        if platform == "windows":
            exe_name += ".exe"

        exe_path = frp_dir / exe_name

        if exe_path.exists():
            return exe_path

        return None

    def get_frp_config_template(self, service_type: str = "client") -> Optional[str]:
        """
       获取FRP配置模板内容

        Args:
            service_type: 服务类型，'client' 或 'server'

        Returns:
            str: 配置模板内容，如果文件不存在则返回None
        """
        # 尝试从Windows版本读取模板（TOML格式）
        windows_dir = self.get_frp_path("windows", "amd64")
        if windows_dir:
            config_file = windows_dir / f"frp{'c' if service_type == 'client' else 's'}.toml"
            if config_file.exists():
                try:
                    return config_file.read_text(encoding="utf-8")
                except Exception:
                    pass

        return None

    def get_nssm_path(self) -> Optional[Path]:
        """
        获取NSSM可执行文件路径（用于Windows服务管理）

        Returns:
            Path: NSSM可执行文件路径，如果不存在则返回None
        """
        nssm_path = self.resources_dir / "nssm.exe"
        if nssm_path.exists():
            return nssm_path
        return None

    def extract_frp_files(self, source_dir: Path, dest_dir: Path) -> bool:
        """
        提取FRP文件到指定目录

        Args:
            source_dir: 源FRP目录
            dest_dir: 目标目录

        Returns:
            bool: 是否成功
        """
        try:
            # 创建目标目录
            dest_dir.mkdir(parents=True, exist_ok=True)

            # 复制FRP可执行文件和配置文件
            for item in source_dir.iterdir():
                if item.is_file():
                    import shutil
                    dest_file = dest_dir / item.name
                    shutil.copy2(item, dest_file)

            return True
        except Exception as e:
            print(f"提取FRP文件失败: {e}")
            return False

    def get_frp_info(self) -> dict:
        """
        获取FRP资源信息

        Returns:
            dict: 包含版本、可用平台等信息
        """
        return {
            "version": self._frp_version,
            "platforms": self.get_available_platforms(),
            "resources_dir": str(self.resources_dir),
            "has_nssm": self.get_nssm_path() is not None
        }

    def verify_frp_files(self, platform: str, arch: str = "amd64") -> dict:
        """
        验证指定平台的FRP文件是否完整

        Args:
            platform: 平台类型
            arch: 架构类型

        Returns:
            dict: 验证结果
        """
        result = {
            "platform": f"{platform}_{arch}",
            "valid": False,
            "missing_files": []
        }

        frp_dir = self.get_frp_path(platform, arch)
        if not frp_dir:
            result["missing_files"].append(f"FRP目录不存在")
            return result

        # 检查必需文件
        required_files = []
        if platform == "windows":
            required_files = ["frpc.exe", "frps.exe"]
        else:
            required_files = ["frpc", "frps"]

        for file_name in required_files:
            file_path = frp_dir / file_name
            if not file_path.exists():
                result["missing_files"].append(f"{file_name} 不存在")

        result["valid"] = len(result["missing_files"]) == 0
        return result
