"""
本地FRP管理面板

支持Windows服务模式（常驻）和进程模式（临时）
"""

from PySide6.QtWidgets import (QWidget, QVBoxLayout, QHBoxLayout, QGridLayout,
                             QLabel, QLineEdit, QPushButton, QRadioButton,
                             QButtonGroup, QGroupBox, QTextEdit, QFileDialog,
                             QMessageBox, QProgressBar, QTableWidget, QTableWidgetItem,
                             QHeaderView, QDialog, QFormLayout)
from PySide6.QtCore import Qt, QThread, Signal
from PySide6.QtGui import QFont
from pathlib import Path


class LocalFrpPanel(QWidget):
    """本地FRP管理面板"""

    # 信号
    log_signal = Signal(str, str)  # (消息, 级别)

    def __init__(self, parent=None):
        super().__init__(parent)
        self.config_path = ""
        self.frp_executable = ""

        # 加载管理器
        self._init_managers()

        # UI布局
        self.init_ui()

        # 加载配置
        self.load_config()

    def _init_managers(self):
        """初始化管理器"""
        try:
            from resource_manager import FrpResourceManager
            from windows_service_manager import WindowsServiceManager
            from process_manager import FrpProcessManager

            self.resource_mgr = FrpResourceManager()
            self.service_mgr = WindowsServiceManager()
            self.process_mgr = FrpProcessManager()

            # 获取FRP可执行文件路径
            frp_path = self.resource_mgr.get_frp_executable('windows', 'amd64', 'client')
            if frp_path:
                self.frp_executable = str(frp_path)

        except Exception as e:
            self.log_signal.emit(f"初始化管理器失败: {str(e)}", "error")

    def init_ui(self):
        """初始化UI"""
        layout = QVBoxLayout(self)

        # 顶部信息栏（简化版）
        info_layout = QHBoxLayout()
        self.version_label = QLabel("FRP版本: 0.67.0")
        self.config_label = QLabel("配置文件: 未选择")
        self.config_label.setStyleSheet("color: gray;")

        # 查看FRP信息按钮
        self.info_btn = QPushButton("详细信息")
        self.info_btn.setMaximumWidth(80)
        self.info_btn.clicked.connect(self.show_frp_info_dialog)

        info_layout.addWidget(self.version_label)
        info_layout.addWidget(self.config_label)
        info_layout.addStretch()
        info_layout.addWidget(self.info_btn)
        layout.addLayout(info_layout)

        # 配置文件操作
        config_file_layout = QHBoxLayout()
        self.browse_config_btn = QPushButton("选择配置文件...")
        self.browse_config_btn.clicked.connect(self.browse_config)
        self.edit_config_btn = QPushButton("编辑配置")
        self.edit_config_btn.clicked.connect(self.edit_config)
        config_file_layout.addWidget(self.browse_config_btn)
        config_file_layout.addWidget(self.edit_config_btn)
        layout.addLayout(config_file_layout)

        # 运行模式选择组（简化）
        mode_group = self._create_mode_group()
        layout.addWidget(mode_group)

        # 服务模式配置（简化版）
        self.service_config_group = self._create_service_config_group_simple()
        layout.addWidget(self.service_config_group)

        # 进程模式配置（简化版）
        self.process_config_group = self._create_process_config_group_simple()
        layout.addWidget(self.process_config_group)

        # 日志查看按钮
        log_layout = QHBoxLayout()
        log_layout.addStretch()
        self.view_log_btn = QPushButton("查看日志输出")
        self.view_log_btn.clicked.connect(self.show_log_dialog)
        log_layout.addWidget(self.view_log_btn)
        layout.addLayout(log_layout)

        layout.addStretch()

    def _create_info_group(self) -> QGroupBox:
        """创建FRP信息组"""
        group = QGroupBox("FRP信息")
        layout = QGridLayout(group)

        # FRP版本
        layout.addWidget(QLabel("FRP版本:"), 0, 0)
        self.version_label = QLabel("0.67.0")
        layout.addWidget(self.version_label, 0, 1)

        # 可执行文件
        layout.addWidget(QLabel("可执行文件:"), 1, 0)
        self.exe_label = QLabel(self.frp_executable or "未找到")
        self.exe_label.setWordWrap(True)
        layout.addWidget(self.exe_label, 1, 1)

        # 配置文件
        layout.addWidget(QLabel("配置文件:"), 2, 0)
        self.config_label = QLabel("未选择")
        self.config_label.setWordWrap(True)
        layout.addWidget(self.config_label, 2, 1)

        # 浏览配置文件按钮
        self.browse_config_btn = QPushButton("浏览...")
        self.browse_config_btn.clicked.connect(self.browse_config)
        layout.addWidget(self.browse_config_btn, 2, 2)

        return group

    def _create_mode_group(self) -> QGroupBox:
        """创建运行模式选择组"""
        group = QGroupBox("运行模式")
        layout = QVBoxLayout(group)

        # 单选按钮
        self.mode_button_group = QButtonGroup(self)

        self.service_mode_radio = QRadioButton("服务模式（常驻）")
        self.service_mode_radio.setToolTip("开机自启，长期运行，需要管理员权限")
        self.service_mode_radio.setChecked(True)
        self.mode_button_group.addButton(self.service_mode_radio, 0)

        self.process_mode_radio = QRadioButton("进程模式（临时）")
        self.process_mode_radio.setToolTip("临时运行，随程序退出，无需管理员权限")
        self.mode_button_group.addButton(self.process_mode_radio, 1)

        # 说明标签
        service_desc = QLabel("    开机自启，长期运行，需要管理员权限")
        service_desc.setStyleSheet("color: gray; font-size: 11px;")

        process_desc = QLabel("    临时运行，随程序退出，无需管理员权限")
        process_desc.setStyleSheet("color: gray; font-size: 11px;")

        layout.addWidget(self.service_mode_radio)
        layout.addWidget(service_desc)
        layout.addWidget(self.process_mode_radio)
        layout.addWidget(process_desc)

        # 连接信号
        self.mode_button_group.buttonClicked.connect(self.on_mode_changed)

        return group

    def _create_service_config_group(self) -> QGroupBox:
        """创建服务模式配置组"""
        group = QGroupBox("服务模式配置")
        layout = QGridLayout(group)

        # 服务名称
        layout.addWidget(QLabel("服务名称:"), 0, 0)
        self.service_name_edit = QLineEdit("FrpClient")
        layout.addWidget(self.service_name_edit, 0, 1)

        # 显示名称
        layout.addWidget(QLabel("显示名称:"), 1, 0)
        self.display_name_edit = QLineEdit("FRP Client Service")
        layout.addWidget(self.display_name_edit, 1, 1)

        # 操作按钮
        button_layout = QHBoxLayout()

        self.install_service_btn = QPushButton("注册服务")
        self.install_service_btn.clicked.connect(self.install_service)
        button_layout.addWidget(self.install_service_btn)

        self.uninstall_service_btn = QPushButton("卸载服务")
        self.uninstall_service_btn.clicked.connect(self.uninstall_service)
        button_layout.addWidget(self.uninstall_service_btn)

        layout.addLayout(button_layout, 2, 0, 1, 2)

        # 服务状态
        layout.addWidget(QLabel("服务状态:"), 3, 0)
        self.service_status_label = QLabel("未安装")
        layout.addWidget(self.service_status_label, 3, 1)

        # 服务控制按钮
        control_layout = QHBoxLayout()

        self.start_service_btn = QPushButton("启动")
        self.start_service_btn.clicked.connect(self.start_service)
        control_layout.addWidget(self.start_service_btn)

        self.stop_service_btn = QPushButton("停止")
        self.stop_service_btn.clicked.connect(self.stop_service)
        control_layout.addWidget(self.stop_service_btn)

        self.restart_service_btn = QPushButton("重启")
        self.restart_service_btn.clicked.connect(self.restart_service)
        control_layout.addWidget(self.restart_service_btn)

        self.refresh_service_btn = QPushButton("刷新状态")
        self.refresh_service_btn.clicked.connect(self.refresh_service_status)
        control_layout.addWidget(self.refresh_service_btn)

        layout.addLayout(control_layout, 4, 0, 1, 2)

        return group

    def _create_process_config_group(self) -> QGroupBox:
        """创建进程模式配置组"""
        group = QGroupBox("进程模式配置")
        layout = QVBoxLayout(group)

        # 操作按钮
        button_layout = QHBoxLayout()

        self.start_process_btn = QPushButton("启动临时进程")
        self.start_process_btn.clicked.connect(self.start_process)
        button_layout.addWidget(self.start_process_btn)

        self.stop_all_process_btn = QPushButton("停止所有进程")
        self.stop_all_process_btn.clicked.connect(self.stop_all_processes)
        button_layout.addWidget(self.stop_all_process_btn)

        layout.addLayout(button_layout)

        # 进程列表
        layout.addWidget(QLabel("运行中的进程:"))
        self.process_table = QTableWidget()
        self.process_table.setColumnCount(4)
        self.process_table.setHorizontalHeaderLabels(["任务名称", "PID", "运行时间", "操作"])

        header = self.process_table.horizontalHeader()
        header.setSectionResizeMode(0, QHeaderView.Stretch)
        header.setSectionResizeMode(1, QHeaderView.ResizeToContents)
        header.setSectionResizeMode(2, QHeaderView.ResizeToContents)
        header.setSectionResizeMode(3, QHeaderView.ResizeToContents)

        self.process_table.setMaximumHeight(150)
        layout.addWidget(self.process_table)

        return group

    def _create_config_group(self) -> QGroupBox:
        """创建配置文件组"""
        group = QGroupBox("配置文件")
        layout = QVBoxLayout(group)

        button_layout = QHBoxLayout()

        self.edit_config_btn = QPushButton("编辑配置文件")
        self.edit_config_btn.clicked.connect(self.edit_config)
        button_layout.addWidget(self.edit_config_btn)

        self.reload_config_btn = QPushButton("重新加载")
        self.reload_config_btn.clicked.connect(self.reload_config)
        button_layout.addWidget(self.reload_config_btn)

        button_layout.addStretch()

        layout.addLayout(button_layout)

        return group

    def _create_output_group(self) -> QGroupBox:
        """创建输出显示组"""
        group = QGroupBox("进程输出")
        layout = QVBoxLayout(group)

        self.output_text = QTextEdit()
        self.output_text.setReadOnly(True)
        self.output_text.setMaximumHeight(150)
        self.output_text.setFont(QFont("Consolas", 9))
        layout.addWidget(self.output_text)

        button_layout = QHBoxLayout()

        self.clear_output_btn = QPushButton("清空输出")
        self.clear_output_btn.clicked.connect(self.clear_output)
        button_layout.addWidget(self.clear_output_btn)

        button_layout.addStretch()

        layout.addLayout(button_layout)

        return group

    def on_mode_changed(self, button):
        """模式切换事件"""
        is_service_mode = (button == self.service_mode_radio)

        # 显示/隐藏相应的配置组
        self.service_config_group.setVisible(is_service_mode)
        self.process_config_group.setVisible(not is_service_mode)

        mode_name = "服务模式" if is_service_mode else "进程模式"
        self.log_signal.emit(f"切换到{mode_name}", "info")

    def browse_config(self):
        """浏览配置文件"""
        file_path, _ = QFileDialog.getOpenFileName(
            self, "选择FRP配置文件", "", "TOML文件 (*.toml);;INI文件 (*.ini);;所有文件 (*)"
        )

        if file_path:
            self.config_path = file_path
            # 只显示文件名，不显示完整路径
            file_name = Path(file_path).name
            self.config_label.setText(f"配置文件: {file_name}")
            self.log_signal.emit(f"选择配置文件: {file_path}", "info")

    def load_config(self):
        """加载配置"""
        # TODO: 从配置文件加载
        pass

    def install_service(self):
        """注册Windows服务"""
        if not self.config_path:
            QMessageBox.warning(self, "警告", "请先选择配置文件")
            return

        if not Path(self.config_path).exists():
            QMessageBox.warning(self, "警告", "配置文件不存在")
            return

        service_name = self.service_name_edit.text().strip()
        display_name = self.display_name_edit.text().strip()

        if not service_name:
            QMessageBox.warning(self, "警告", "请输入服务名称")
            return

        success, message = self.service_mgr.install_service(
            service_name=service_name,
            display_name=display_name,
            executable_path=self.frp_executable,
            config_path=self.config_path,
            description="FRP Client - 内网穿透服务"
        )

        if success:
            self.log_signal.emit(message, "success")
            QMessageBox.information(self, "成功", message)
            self.refresh_service_status()
        else:
            self.log_signal.emit(message, "error")
            QMessageBox.warning(self, "失败", message)

    def uninstall_service(self):
        """卸载Windows服务"""
        service_name = self.service_name_edit.text().strip()

        if not service_name:
            QMessageBox.warning(self, "警告", "请输入服务名称")
            return

        reply = QMessageBox.question(
            self, "确认卸载",
            f"确定要卸载服务 '{service_name}' 吗？",
            QMessageBox.Yes | QMessageBox.No
        )

        if reply == QMessageBox.Yes:
            success, message = self.service_mgr.uninstall_service(service_name)

            if success:
                self.log_signal.emit(message, "success")
                QMessageBox.information(self, "成功", message)
                self.refresh_service_status()
            else:
                self.log_signal.emit(message, "error")
                QMessageBox.warning(self, "失败", message)

    def start_service(self):
        """启动服务"""
        service_name = self.service_name_edit.text().strip()
        success, message = self.service_mgr.start_service(service_name)

        if success:
            self.log_signal.emit(message, "success")
        else:
            self.log_signal.emit(message, "error")

        self.refresh_service_status()

    def stop_service(self):
        """停止服务"""
        service_name = self.service_name_edit.text().strip()
        success, message = self.service_mgr.stop_service(service_name)

        if success:
            self.log_signal.emit(message, "success")
        else:
            self.log_signal.emit(message, "error")

        self.refresh_service_status()

    def restart_service(self):
        """重启服务"""
        service_name = self.service_name_edit.text().strip()
        success, message = self.service_mgr.restart_service(service_name)

        if success:
            self.log_signal.emit(message, "success")
        else:
            self.log_signal.emit(message, "error")

        self.refresh_service_status()

    def refresh_service_status(self):
        """刷新服务状态"""
        service_name = self.service_name_edit.text().strip()
        status = self.service_mgr.get_service_status(service_name)

        if status['exists']:
            state_text = "运行中" if status['running'] else "已停止"
            self.service_status_label.setText(state_text)
        else:
            self.service_status_label.setText("未安装")

    def start_process(self):
        """启动临时进程"""
        if not self.config_path:
            QMessageBox.warning(self, "警告", "请先选择配置文件")
            return

        if not Path(self.config_path).exists():
            QMessageBox.warning(self, "警告", "配置文件不存在")
            return

        success, task_id, message = self.process_mgr.start_process(
            executable_path=self.frp_executable,
            config_path=self.config_path,
            task_name="FRP Client",
            output_callback=self.on_process_output,
            show_console=False
        )

        if success:
            self.log_signal.emit(message, "success")
            self.refresh_process_list()
        else:
            self.log_signal.emit(message, "error")
            QMessageBox.warning(self, "失败", message)

    def stop_all_processes(self):
        """停止所有进程"""
        success_count, fail_count = self.process_mgr.stop_all_processes()

        message = f"已停止 {success_count} 个进程"
        if fail_count > 0:
            message += f"，{fail_count} 个失败"

        self.log_signal.emit(message, "info" if fail_count == 0 else "warning")
        self.refresh_process_list()

    def refresh_process_list(self):
        """刷新进程列表"""
        processes = self.process_mgr.get_all_processes()

        self.process_table.setRowCount(len(processes))

        for i, proc in enumerate(processes):
            self.process_table.setItem(i, 0, QTableWidgetItem(proc['task_name']))
            self.process_table.setItem(i, 1, QTableWidgetItem(str(proc['pid']) if proc['pid'] else "-"))
            self.process_table.setItem(i, 2, QTableWidgetItem(proc['runtime']))

            # 停止按钮
            stop_btn = QPushButton("停止")
            stop_btn.clicked.connect(lambda checked, task_id=proc['task_id']: self.stop_process(task_id))
            self.process_table.setCellWidget(i, 3, stop_btn)

    def stop_process(self, task_id: str):
        """停止指定进程"""
        success, message = self.process_mgr.stop_process(task_id)

        if success:
            self.log_signal.emit(message, "success")
        else:
            self.log_signal.emit(message, "error")

        self.refresh_process_list()

    def on_process_output(self, task_id: str, line: str):
        """进程输出回调"""
        self.output_text.append(f"[{task_id}] {line}")

    def edit_config(self):
        """编辑配置文件"""
        if not self.config_path:
            QMessageBox.warning(self, "警告", "请先选择配置文件")
            return

        # 使用系统默认程序打开
        import os
        import subprocess

        try:
            if os.name == 'nt':  # Windows
                os.startfile(self.config_path)
            else:  # macOS/Linux
                subprocess.call(['xdg-open', self.config_path])
        except Exception as e:
            QMessageBox.warning(self, "警告", f"无法打开配置文件: {str(e)}")

    def reload_config(self):
        """重新加载配置"""
        self.log_signal.emit("配置已重新加载", "info")

    def clear_output(self):
        """清空输出"""
        if hasattr(self, 'output_text'):
            self.output_text.clear()

    def _create_mode_group(self) -> QGroupBox:
        """创建运行模式选择组（简化版）"""
        group = QGroupBox("运行模式")
        layout = QHBoxLayout(group)

        self.mode_button_group = QButtonGroup()

        self.service_mode_radio = QRadioButton("服务模式（常驻）")
        self.service_mode_radio.setToolTip("开机自启，长期运行，需要管理员权限")
        self.service_mode_radio.setChecked(True)
        self.mode_button_group.addButton(self.service_mode_radio, 0)

        self.process_mode_radio = QRadioButton("进程模式（临时）")
        self.process_mode_radio.setToolTip("临时运行，随程序退出，无需管理员权限")
        self.mode_button_group.addButton(self.process_mode_radio, 1)

        layout.addWidget(self.service_mode_radio)
        layout.addWidget(self.process_mode_radio)
        layout.addStretch()

        # 连接信号
        self.mode_button_group.buttonClicked.connect(self.on_mode_changed)

        return group

    def _create_service_config_group_simple(self) -> QGroupBox:
        """创建服务模式配置组（简化版）"""
        group = QGroupBox("服务模式")
        layout = QGridLayout(group)

        # 服务名称
        layout.addWidget(QLabel("服务名称:"), 0, 0)
        self.service_name_edit = QLineEdit("FrpClient")
        layout.addWidget(self.service_name_edit, 0, 1)

        # 主操作按钮
        button_layout = QHBoxLayout()

        self.install_service_btn = QPushButton("注册服务")
        self.install_service_btn.clicked.connect(self.install_service)
        button_layout.addWidget(self.install_service_btn)

        self.uninstall_service_btn = QPushButton("卸载")
        self.uninstall_service_btn.clicked.connect(self.uninstall_service)
        button_layout.addWidget(self.uninstall_service_btn)

        self.start_service_btn = QPushButton("启动")
        self.start_service_btn.clicked.connect(self.start_service)
        button_layout.addWidget(self.start_service_btn)

        self.stop_service_btn = QPushButton("停止")
        self.stop_service_btn.clicked.connect(self.stop_service)
        button_layout.addWidget(self.stop_service_btn)

        self.service_status_label = QLabel("未安装")
        self.service_status_label.setStyleSheet("color: gray; padding: 5px;")
        button_layout.addWidget(self.service_status_label)

        self.service_detail_btn = QPushButton("高级")
        self.service_detail_btn.setMaximumWidth(60)
        self.service_detail_btn.clicked.connect(self.show_service_detail_dialog)
        button_layout.addWidget(self.service_detail_btn)

        layout.addLayout(button_layout, 1, 0, 1, 2)

        return group

    def _create_process_config_group_simple(self) -> QGroupBox:
        """创建进程模式配置组（简化版）"""
        group = QGroupBox("进程模式")
        layout = QVBoxLayout(group)

        # 主操作按钮
        button_layout = QHBoxLayout()

        self.start_process_btn = QPushButton("启动临时进程")
        self.start_process_btn.clicked.connect(self.start_process)
        button_layout.addWidget(self.start_process_btn)

        self.stop_all_process_btn = QPushButton("停止所有进程")
        self.stop_all_process_btn.clicked.connect(self.stop_all_processes)
        button_layout.addWidget(self.stop_all_process_btn)

        self.process_detail_btn = QPushButton("查看进程")
        self.process_detail_btn.clicked.connect(self.show_process_detail_dialog)
        button_layout.addWidget(self.process_detail_btn)

        layout.addLayout(button_layout)

        return group

    def show_frp_info_dialog(self):
        """显示FRP详细信息对话框"""
        dialog = QDialog(self)
        dialog.setWindowTitle("FRP详细信息")
        dialog.resize(500, 200)

        layout = QVBoxLayout(dialog)

        # 信息展示
        info_layout = QFormLayout()

        info_layout.addRow("FRP版本:", QLabel("0.67.0"))
        info_layout.addRow("可执行文件:", QLabel(self.frp_executable or "未找到"))
        info_layout.addRow("安装路径:", QLabel(str(self.resource_mgr.get_resources_dir())))

        nssm_path = self.resource_mgr.get_nssm_path()
        info_layout.addRow("NSSM工具:", QLabel(str(nssm_path) if nssm_path else "未找到"))

        info_layout.addRow("支持平台:", QLabel("Windows (amd64), Linux (amd64)"))

        layout.addLayout(info_layout)

        # 关闭按钮
        close_btn = QPushButton("关闭")
        close_btn.clicked.connect(dialog.accept)
        layout.addWidget(close_btn)

        dialog.exec()

    def show_service_detail_dialog(self):
        """显示服务详细控制对话框"""
        dialog = QDialog(self)
        dialog.setWindowTitle("Windows服务管理")
        dialog.resize(400, 300)

        layout = QVBoxLayout(dialog)

        # 服务状态
        status_layout = QFormLayout()
        service_name = self.service_name_edit.text().strip()

        if service_name:
            status = self.service_mgr.get_service_status(service_name)
            status_layout.addRow("服务名称:", QLabel(status.get('service_name', service_name)))
            status_layout.addRow("运行状态:", QLabel("运行中" if status.get('running') else "已停止"))
            status_layout.addRow("已启用:", QLabel("是" if status.get('exists') else "否"))

        layout.addLayout(status_layout)

        # 详细控制按钮
        control_layout = QHBoxLayout()

        self.detail_restart_btn = QPushButton("重启服务")
        self.detail_restart_btn.clicked.connect(self.restart_service)
        control_layout.addWidget(self.detail_restart_btn)

        self.detail_refresh_btn = QPushButton("刷新状态")
        self.detail_refresh_btn.clicked.connect(self.refresh_service_status)
        control_layout.addWidget(self.detail_refresh_btn)

        layout.addLayout(control_layout)

        layout.addStretch()

        # 关闭按钮
        close_btn = QPushButton("关闭")
        close_btn.clicked.connect(dialog.accept)
        layout.addWidget(close_btn)

        dialog.exec()

    def show_process_detail_dialog(self):
        """显示进程详细信息对话框"""
        dialog = QDialog(self)
        dialog.setWindowTitle("进程列表")
        dialog.resize(600, 400)

        layout = QVBoxLayout(dialog)

        # 进程列表
        self.process_table = QTableWidget()
        self.process_table.setColumnCount(4)
        self.process_table.setHorizontalHeaderLabels(["任务名称", "PID", "运行时间", "操作"])

        header = self.process_table.horizontalHeader()
        header.setSectionResizeMode(0, QHeaderView.Stretch)
        header.setSectionResizeMode(1, QHeaderView.ResizeToContents)
        header.setSectionResizeMode(2, QHeaderView.ResizeToContents)
        header.setSectionResizeMode(3, QHeaderView.ResizeToContents)

        layout.addWidget(self.process_table)

        # 刷新进程列表
        self.refresh_process_list()

        # 底部按钮
        button_layout = QHBoxLayout()

        refresh_btn = QPushButton("刷新")
        refresh_btn.clicked.connect(self.refresh_process_list)
        button_layout.addWidget(refresh_btn)

        button_layout.addStretch()

        close_btn = QPushButton("关闭")
        close_btn.clicked.connect(dialog.accept)
        button_layout.addWidget(close_btn)

        layout.addLayout(button_layout)

        dialog.exec()

    def show_log_dialog(self):
        """显示日志输出对话框"""
        dialog = QDialog(self)
        dialog.setWindowTitle("进程日志输出")
        dialog.resize(700, 500)

        layout = QVBoxLayout(dialog)

        # 日志文本框
        self.output_text = QTextEdit()
        self.output_text.setReadOnly(True)
        self.output_text.setFont(QFont("Consolas", 9))
        layout.addWidget(self.output_text)

        # 底部按钮
        button_layout = QHBoxLayout()

        self.clear_output_btn = QPushButton("清空日志")
        self.clear_output_btn.clicked.connect(self.clear_output)
        button_layout.addWidget(self.clear_output_btn)

        button_layout.addStretch()

        close_btn = QPushButton("关闭")
        close_btn.clicked.connect(dialog.accept)
        button_layout.addWidget(close_btn)

        layout.addLayout(button_layout)

        dialog.exec()
