"""
FRP进程管理器

管理临时启动的FRP客户端进程（临时模式）
"""

import subprocess
import threading
import time
from pathlib import Path
from typing import Dict, List, Optional, Callable
from datetime import datetime
import uuid


class FrpProcess:
    """单个FRP进程实例"""

    def __init__(self, task_id: str, task_name: str, process: subprocess.Popen,
                 executable_path: str, config_path: str, start_time: datetime):
        self.task_id = task_id
        self.task_name = task_name
        self.process = process
        self.executable_path = executable_path
        self.config_path = config_path
        self.start_time = start_time
        self.output_lines = []
        self.output_callback = None
        self.output_thread = None
        self._stop_flag = threading.Event()

    def get_pid(self) -> Optional[int]:
        """获取进程ID"""
        if self.process and self.process.poll() is None:
            return self.process.pid
        return None

    def is_running(self) -> bool:
        """检查进程是否正在运行"""
        return self.process and self.process.poll() is None

    def get_runtime(self) -> str:
        """获取运行时间"""
        if not self.start_time:
            return "00:00:00"

        delta = datetime.now() - self.start_time
        hours, remainder = divmod(int(delta.total_seconds()), 3600)
        minutes, seconds = divmod(remainder, 60)
        return f"{hours:02d}:{minutes:02d}:{seconds:02d}"

    def get_output(self) -> str:
        """获取进程输出"""
        return "\n".join(self.output_lines)

    def stop(self) -> bool:
        """停止进程"""
        self._stop_flag.set()

        if self.process:
            try:
                self.process.terminate()
                try:
                    self.process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    self.process.kill()
                    self.process.wait()
                return True
            except Exception:
                return False
        return False


class FrpProcessManager:
    """FRP进程管理器 - 管理临时FRP进程（临时模式）

    用于管理临时启动的FRP客户端进程：
    - 随本程序启动而启动
    - 随本程序退出而终止
    - 实时查看进程输出
    - 无需管理员权限
    - 适合测试和短期使用
    """

    def __init__(self):
        """初始化进程管理器"""
        self.processes: Dict[str, FrpProcess] = {}
        self._lock = threading.Lock()

    def _generate_task_id(self) -> str:
        """生成任务ID"""
        return f"frpc-{uuid.uuid4().hex[:8]}"

    def _read_process_output(self, frp_process: FrpProcess):
        """读取进程输出的线程函数"""
        process = frp_process.process

        try:
            # 读取stdout
            if process.stdout:
                for line in iter(process.stdout.readline, ''):
                    if frp_process._stop_flag.is_set():
                        break
                    if line:
                        line_text = line.rstrip('\n\r')
                        frp_process.output_lines.append(line_text)

                        # 限制输出行数
                        if len(frp_process.output_lines) > 1000:
                            frp_process.output_lines = frp_process.output_lines[-1000:]

                        # 调用回调函数
                        if frp_process.output_callback:
                            try:
                                frp_process.output_callback(frp_process.task_id, line_text)
                            except Exception:
                                pass

        except Exception:
            pass

    def start_process(self,
                     executable_path: str,
                     config_path: str,
                     task_name: str = None,
                     output_callback: Optional[Callable] = None,
                     show_console: bool = False) -> tuple[bool, str, str]:
        """
        启动FRP进程

        Args:
            executable_path: 可执行文件路径
            config_path: 配置文件路径
            task_name: 任务名称
            output_callback: 输出回调函数
            show_console: 是否显示控制台窗口

        Returns:
            tuple[bool, str, str]: (是否成功, 任务ID, 消息)
        """
        try:
            # 检查文件是否存在
            if not Path(executable_path).exists():
                return False, "", f"可执行文件不存在: {executable_path}"

            if not Path(config_path).exists():
                return False, "", f"配置文件不存在: {config_path}"

            # 生成任务ID
            task_id = self._generate_task_id()
            if not task_name:
                task_name = f"FRP Client {task_id}"

            # 构建命令
            cmd = [executable_path, '-c', config_path]

            # 创建进程
            startupinfo = None
            if not show_console:
                # Windows下隐藏控制台窗口
                startupinfo = subprocess.STARTUPINFO()
                startupinfo.dwFlags |= subprocess.STARTF_USESHOWWINDOW
                startupinfo.wShowWindow = subprocess.SW_HIDE

            process = subprocess.Popen(
                cmd,
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                text=True,
                bufsize=1,
                startupinfo=startupinfo
            )

            # 创建FrpProcess对象
            frp_process = FrpProcess(
                task_id=task_id,
                task_name=task_name,
                process=process,
                executable_path=executable_path,
                config_path=config_path,
                start_time=datetime.now()
            )
            frp_process.output_callback = output_callback

            # 启动输出读取线程
            output_thread = threading.Thread(
                target=self._read_process_output,
                args=(frp_process,),
                daemon=True
            )
            output_thread.start()
            frp_process.output_thread = output_thread

            # 保存到进程列表
            with self._lock:
                self.processes[task_id] = frp_process

            return True, task_id, f"进程 '{task_name}' 启动成功 (PID: {process.pid})"

        except Exception as e:
            return False, "", f"启动进程失败: {str(e)}"

    def stop_process(self, task_id: str) -> tuple[bool, str]:
        """
        停止指定进程

        Args:
            task_id: 任务ID

        Returns:
            tuple[bool, str]: (是否成功, 消息)
        """
        try:
            with self._lock:
                frp_process = self.processes.get(task_id)
                if not frp_process:
                    return False, f"进程 {task_id} 不存在"

                if frp_process.stop():
                    del self.processes[task_id]
                    return True, f"进程 '{frp_process.task_name}' 已停止"
                else:
                    return False, f"停止进程失败"

        except Exception as e:
            return False, f"停止进程异常: {str(e)}"

    def stop_all_processes(self) -> tuple[int, int]:
        """
        停止所有进程

        Returns:
            tuple[int, int]: (成功数量, 失败数量)
        """
        success_count = 0
        fail_count = 0

        with self._lock:
            task_ids = list(self.processes.keys())

        for task_id in task_ids:
            success, _ = self.stop_process(task_id)
            if success:
                success_count += 1
            else:
                fail_count += 1

        return success_count, fail_count

    def get_process_status(self, task_id: str) -> Optional[Dict]:
        """
        获取进程状态

        Args:
            task_id: 任务ID

        Returns:
            Dict: 进程状态信息
        """
        with self._lock:
            frp_process = self.processes.get(task_id)
            if not frp_process:
                return None

            return {
                'task_id': frp_process.task_id,
                'task_name': frp_process.task_name,
                'pid': frp_process.get_pid(),
                'running': frp_process.is_running(),
                'runtime': frp_process.get_runtime(),
                'executable': str(frp_process.executable_path),
                'config': str(frp_process.config_path),
                'start_time': frp_process.start_time.strftime("%Y-%m-%d %H:%M:%S")
            }

    def get_all_processes(self) -> List[Dict]:
        """
        获取所有进程状态

        Returns:
            List[Dict]: 进程状态列表
        """
        processes = []

        with self._lock:
            for task_id, frp_process in self.processes.items():
                processes.append({
                    'task_id': frp_process.task_id,
                    'task_name': frp_process.task_name,
                    'pid': frp_process.get_pid(),
                    'running': frp_process.is_running(),
                    'runtime': frp_process.get_runtime(),
                    'executable': str(frp_process.executable_path),
                    'config': str(frp_process.config_path),
                    'start_time': frp_process.start_time.strftime("%Y-%m-%d %H:%M:%S")
                })

        return processes

    def is_process_running(self, task_id: str) -> bool:
        """
        检查进程是否正在运行

        Args:
            task_id: 任务ID

        Returns:
            bool: 是否正在运行
        """
        status = self.get_process_status(task_id)
        return status is not None and status['running']

    def read_process_output(self, task_id: str, max_lines: int = 100) -> str:
        """
        读取进程输出

        Args:
            task_id: 任务ID
            max_lines: 最大行数

        Returns:
            str: 进程输出
        """
        with self._lock:
            frp_process = self.processes.get(task_id)
            if not frp_process:
                return ""

            output = frp_process.get_output()
            lines = output.split('\n')

            if len(lines) > max_lines:
                lines = lines[-max_lines:]

            return '\n'.join(lines)

    def clean_dead_processes(self) -> int:
        """
        清理已死亡的进程

        Returns:
            int: 清理的进程数量
        """
        cleaned = 0

        with self._lock:
            dead_tasks = []
            for task_id, frp_process in self.processes.items():
                if not frp_process.is_running():
                    dead_tasks.append(task_id)

            for task_id in dead_tasks:
                del self.processes[task_id]
                cleaned += 1

        return cleaned

    def get_active_count(self) -> int:
        """获取活动进程数量"""
        with self._lock:
            return sum(1 for p in self.processes.values() if p.is_running())
